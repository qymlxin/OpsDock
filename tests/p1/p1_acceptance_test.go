package p1_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/plugins/approval/feishu"
	"example.com/opsdock/tests/pgharness"
)

func doJSON(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

// TestP1_DisabledPluginsHaveZeroFactoryCalls verifies ARC-04/ARC-13: when P1 plugins are disabled,
// FactoryCalls == 0, capabilities hide P1 features, and P1 endpoints return CAPABILITY_DISABLED.
func TestP1_DisabledPluginsHaveZeroFactoryCalls(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p1-off",
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog", "materials"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	for _, pid := range []string{
		"ops", "database", "access", "gateway", "ci.builtin",
		"job.shell", "deploy.docker", "deploy.systemd", "deploy.pm2",
		"datasource.sqlite", "datasource.postgres", "approval.feishu",
	} {
		if app.Plugins.IsEnabled(pid) {
			t.Fatalf("expected P1 plugin %s to be disabled", pid)
		}
		if fc := app.Plugins.FactoryCalls(pid); fc != 0 {
			t.Fatalf("ARC-04 violation: disabled P1 plugin %s had FactoryCalls=%d", pid, fc)
		}
	}

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)
	code, err := app.Identity.RotatePairingToken()
	if err != nil {
		t.Fatal(err)
	}
	tok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("capabilities status %d: %s", resp.StatusCode, raw)
	}
	if strings.Contains(string(raw), "ops.hosts") || strings.Contains(string(raw), "db.workbench") {
		t.Fatalf("disabled P1 features leaked into capabilities: %s", raw)
	}

	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/hosts", tok, nil)
	if resp.StatusCode == 200 || !strings.Contains(string(raw), "CAPABILITY_DISABLED") {
		t.Fatalf("expected CAPABILITY_DISABLED for /api/v1/hosts when ops disabled, got %d: %s", resp.StatusCode, raw)
	}
}

func runP1FullSuite(t *testing.T, driver string, dsnEnv string) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p1-" + driver,
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: driver, DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{
				"catalog", "materials", "templates", "approvals", "releases",
				"artifact.oci", "config.yaml",
				"deploy.sandbox", "deploy.docker", "deploy.systemd", "deploy.pm2",
				"approval.sandbox",
				"ops", "job.shell",
				"database", "datasource.sqlite", "datasource.postgres",
				"access", "gateway", "ci.builtin",
			},
		},
	}
	if driver == "postgres" {
		cfg.Storage.DSNRef = "env:" + dsnEnv
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("[%s] NewApp: %v", driver, err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)

	code, err := app.Identity.RotatePairingToken()
	if err != nil {
		t.Fatal(err)
	}
	adminTok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}
	// Issue an operator token (non-admin) with limited permissions
	opPrincipal := kernel.Principal{
		ID:          "op-user-1",
		Name:        "Operator One",
		WorkspaceID: "default",
		Roles:       []string{"operator"},
		IsAdmin:     false,
	}
	opTok, _, err := app.Identity.IssueSession(ctx, opPrincipal, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Capabilities advertise P1 features when enabled
	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", adminTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("capabilities failed: %d %s", resp.StatusCode, raw)
	}
	for _, feat := range []string{"ops.hosts", "db.workbench", "access.grants", "gateway.routes", "ci.builtin", "deploy.docker", "deploy.systemd", "deploy.pm2"} {
		if !strings.Contains(string(raw), feat) {
			t.Fatalf("expected capability feature %q in %s", feat, raw)
		}
	}

	// 2. OPS-01..06: Hosts + Job Template + Controlled Batch Job + Unknown Zero-Replay
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/hosts", adminTok, map[string]any{
		"id": "host-a", "name": "app-node-1", "address": "10.0.0.11", "sshPort": 22, "networkZone": "prod-a", "os": "linux", "arch": "amd64",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create host-a failed: %d %s", resp.StatusCode, raw)
	}
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/hosts", adminTok, map[string]any{
		"id": "host-b", "name": "app-node-2", "address": "10.0.0.12", "sshPort": 22, "networkZone": "prod-a", "os": "linux", "arch": "amd64",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create host-b failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/job-templates", adminTok, map[string]any{
		"id": "jt-health", "name": "Health Check", "version": 1, "executor": "job.shell", "scriptBody": "curl -sf http://127.0.0.1:{{port}}/health", "timeoutSec": 30, "idempotent": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create job template failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/job-runs", adminTok, map[string]any{
		"templateId": "jt-health", "version": 1, "targetHosts": []string{"host-a", "host-b"}, "args": map[string]string{"port": "8080"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("run batch job failed: %d %s", resp.StatusCode, raw)
	}
	var jrun ports.JobRun
	_ = json.Unmarshal(raw, &jrun)
	if jrun.Status != "succeeded" || !strings.Contains(jrun.OutputSummary, "host-a") || !strings.Contains(jrun.OutputSummary, "8080") {
		t.Fatalf("unexpected batch job result: %+v", jrun)
	}
	// Unknown result zero auto-replay guard
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/job-templates", adminTok, map[string]any{
		"id": "jt-unk", "name": "Unknown Sim", "version": 1, "executor": "job.shell", "scriptBody": "INJECT_UNKNOWN",
	})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/job-runs", adminTok, map[string]any{
		"templateId": "jt-unk", "version": 1, "targetHosts": []string{"host-a"},
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"status":"unknown"`) {
		t.Fatalf("expected unknown job status, got %d %s", resp.StatusCode, raw)
	}

	// 3. RUN-04..06: Host Deployers (deploy.docker, deploy.systemd, deploy.pm2)
	relRaw, ok := app.Ports.Lookup("releases.service")
	if !ok {
		t.Fatal("releases.service missing")
	}
	relSvc := relRaw.(*releases.Service)
	for _, depID := range []string{"deploy.docker", "deploy.systemd", "deploy.pm2"} {
		dep, ok := relSvc.Deployer(depID)
		if !ok {
			t.Fatalf("deployer %s not registered", depID)
		}
		tgt := ports.Target{ID: "tgt-" + depID, Name: "order-api", Environment: "staging", Deployer: depID}
		tp := ports.TargetPlan{
			TargetID:    tgt.ID,
			Environment: "staging",
			Bindings: map[string]ports.EffectiveBinding{
				"appImage": {RoleName: "appImage", Type: "artifact.oci", MaterialID: "mat-app", VersionID: "v2.1.0", Digest: "sha256:abcdef012345", Metadata: map[string]any{"repository": "registry.local/order-api"}},
			},
		}
		rendered, err := dep.Render(ctx, tgt, tp)
		if err != nil || rendered == "" {
			t.Fatalf("%s render failed: %v", depID, err)
		}
		if err := dep.Preflight(ctx, tgt, tp); err != nil {
			t.Fatalf("%s preflight failed: %v", depID, err)
		}
		res, err := dep.Apply(ctx, ports.DeployRequest{ReleaseID: "rel-1", Target: tgt, TargetPlan: tp, OperationID: "op-1"})
		if err != nil || res.Status != "succeeded" {
			t.Fatalf("%s apply failed: %+v err=%v", depID, res, err)
		}
		obs, err := dep.Observe(ctx, tgt, "op-1")
		if err != nil || obs.HealthStatus != "healthy" {
			t.Fatalf("%s observe failed: %+v err=%v", depID, obs, err)
		}
		rb, err := dep.Rollback(ctx, ports.DeployRequest{ReleaseID: "rel-1", Target: tgt, OperationID: "op-rb-1"}, map[string]string{"appImage": "v2.0.0"})
		if err != nil || rb.ActualVersions["appImage"] != "v2.0.0" {
			t.Fatalf("%s rollback failed: %+v err=%v", depID, rb, err)
		}
	}

	// 4. DB-01..08: Real SQLite datasource + Real PG16 datasource (when driver==postgres)
	testDBPath := filepath.Join(tmp, "biz.db")
	bizDB, err := sql.Open("sqlite", testDBPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bizDB.Exec(`
		CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT, phone TEXT);
		INSERT INTO users (id, name, phone) VALUES (1, 'Alice', '13800138000'), (2, 'Bob', '13900139000');
		CREATE TABLE secrets_tbl (id INTEGER PRIMARY KEY, secret TEXT);
		INSERT INTO secrets_tbl (id, secret) VALUES (1, 'TOP_SECRET');
	`)
	_ = bizDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_BIZ_SQLITE_DSN", testDBPath)

	// Plaintext DSN must be rejected (DB-01)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources", adminTok, map[string]any{
		"id": "ds-bad", "name": "Bad Plaintext", "engine": "sqlite", "dsnRef": testDBPath, "readOnlyAllowed": true,
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for plaintext dsnRef, got %d", resp.StatusCode)
	}

	// Register real SQLite datasource with env: ref, table allowlist & sensitive column masking
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources", adminTok, map[string]any{
		"id": "ds-sqlite-1", "name": "Biz SQLite", "engine": "sqlite", "dsnRef": "env:TEST_BIZ_SQLITE_DSN",
		"readOnlyAllowed": true, "allowedTables": []string{"users"}, "sensitiveCols": []string{"phone"}, "environment": "prod",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create sqlite datasource failed: %d %s", resp.StatusCode, raw)
	}

	// Read-only query with real masking (DB-03, DB-06)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-sqlite-1/query", adminTok, map[string]any{
		"sql": "SELECT id, name, phone FROM users ORDER BY id", "maxRows": 10,
	})
	if resp.StatusCode != 200 {
		t.Fatalf("read-only query failed: %d %s", resp.StatusCode, raw)
	}
	var qres ports.SQLQueryResult
	_ = json.Unmarshal(raw, &qres)
	if qres.RowCount != 2 || qres.Rows[0]["phone"] != "***MASKED***" || strings.Contains(string(raw), "13800138000") {
		t.Fatalf("masking failed! raw=%s", raw)
	}

	// Disallowed table blocked (DB-02)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-sqlite-1/query", adminTok, map[string]any{
		"sql": "SELECT * FROM secrets_tbl",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for disallowed table secrets_tbl, got %d", resp.StatusCode)
	}

	// Destructive SQL blocked in read-only workbench (DB-04)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-sqlite-1/query", adminTok, map[string]any{
		"sql": "DROP TABLE users",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for DROP TABLE in read-only query, got %d", resp.StatusCode)
	}

	// Grant op-user-1 db.ticket.submit so SQL ticket submission is explicitly RBAC-authorized (v1.2)
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{
		ID: "pol-p1-op-sqlticket", WorkspaceID: "default", Subject: "op-user-1", ProjectID: "*", TargetID: "*", Action: "db.ticket.submit", Effect: "allow",
	})

	// DELETE without WHERE rejected at ticket submission (DB-04/08)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets", opTok, map[string]any{
		"dataSourceId": "ds-sqlite-1", "sqlText": "DELETE FROM users",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for DELETE without WHERE, got %d", resp.StatusCode)
	}

	// Valid SQL ticket: operator submits -> self-approve rejected -> admin approves & executes real DML (DB-05)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets", opTok, map[string]any{
		"dataSourceId": "ds-sqlite-1", "sqlText": "UPDATE users SET name = 'AliceUpdated' WHERE id = 1",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("submit sql ticket failed: %d %s", resp.StatusCode, raw)
	}
	var ticket ports.SQLTicket
	_ = json.Unmarshal(raw, &ticket)

	// Self-approve blocked
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets/"+ticket.ID+"/approve-execute", opTok, nil)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 on SQL ticket self-approval, got %d", resp.StatusCode)
	}
	// Distinct admin approves & executes
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets/"+ticket.ID+"/approve-execute", adminTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("approve-execute sql ticket failed: %d %s", resp.StatusCode, raw)
	}
	_ = json.Unmarshal(raw, &ticket)
	if ticket.Status != "executed" || ticket.AffectedRows != 1 {
		t.Fatalf("expected executed ticket with affectedRows=1, got %+v", ticket)
	}

	// Verify real DB row changed
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-sqlite-1/query", adminTok, map[string]any{
		"sql": "SELECT name FROM users WHERE id = 1",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "AliceUpdated") {
		t.Fatalf("expected AliceUpdated in real SQLite DB, got %s", raw)
	}

	// When running on real PG16, ALSO test real datasource.postgres read-only masking + DML ticket!
	if driver == "postgres" {
		pgDSN := app.Config.Storage.DSNRef
		realDSN, err := app.Secrets.Resolve(ctx, pgDSN)
		if err != nil {
			t.Fatal(err)
		}
		pgDB, err := sql.Open("pgx", realDSN)
		if err != nil {
			t.Fatal(err)
		}
		_, err = pgDB.Exec(`CREATE TABLE IF NOT EXISTS p1_pg_customers (id INT PRIMARY KEY, email TEXT, phone TEXT); DELETE FROM p1_pg_customers; INSERT INTO p1_pg_customers VALUES (1, 'pg@opsdock.dev', '18600001111');`)
		_ = pgDB.Close()
		if err != nil {
			t.Fatalf("seed pg biz table: %v", err)
		}
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources", adminTok, map[string]any{
			"id": "ds-pg-1", "name": "PG16 Prod", "engine": "postgres", "dsnRef": "env:" + dsnEnv,
			"readOnlyAllowed": true, "allowedTables": []string{"p1_pg_customers"}, "sensitiveCols": []string{"phone"}, "environment": "prod",
		})
		if resp.StatusCode != 201 {
			t.Fatalf("create pg datasource failed: %d %s", resp.StatusCode, raw)
		}
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-pg-1/query", adminTok, map[string]any{
			"sql": "SELECT id, email, phone FROM p1_pg_customers",
		})
		if resp.StatusCode != 200 || !strings.Contains(string(raw), "***MASKED***") || strings.Contains(string(raw), "18600001111") {
			t.Fatalf("real PG16 masked query failed: %d %s", resp.StatusCode, raw)
		}
	}

	// 5. IAM-07 & IAM-10: Temporary Grant + Real Casbin Enforcement + Expiry Reclaimer + Break-Glass
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "tgt-prod-secret", "projectId": "proj-sec", "name": "prod-secret", "environment": "prod", "deployer": "deploy.sandbox", "isProduction": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create target failed: %d %s", resp.StatusCode, raw)
	}
	// Operator initially has NO access to tgt-prod-secret
	resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/targets/tgt-prod-secret", opTok, nil)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 before temp grant, got %d", resp.StatusCode)
	}
	// Admin issues 1-second temporary grant
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/temp-grants", adminTok, map[string]any{
		"projectId": "proj-sec", "principalId": "op-user-1", "targetId": "tgt-prod-secret", "action": "target.read", "reason": "on-call incident #42", "ttlSeconds": 1, "isEmergency": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create temp grant failed: %d %s", resp.StatusCode, raw)
	}
	var grant ports.TempGrant
	_ = json.Unmarshal(raw, &grant)
	if !grant.IsEmergency || !grant.ReviewNeeded {
		t.Fatalf("break-glass must set reviewNeeded=true: %+v", grant)
	}
	// Operator NOW has access!
	resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/targets/tgt-prod-secret", opTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 during active temp grant, got %d", resp.StatusCode)
	}
	// Wait for expiry and run reclaimer -> operator immediately 403 again!
	time.Sleep(1200 * time.Millisecond)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/temp-grants/reclaim", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"reclaimed":1`) {
		t.Fatalf("reclaim failed: %d %s", resp.StatusCode, raw)
	}
	resp, _ = doJSON(t, http.MethodGet, ts.URL+"/api/v1/targets/tgt-prod-secret", opTok, nil)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 immediately after temp grant expiry reclaim, got %d", resp.StatusCode)
	}

	// 6. GW-01..03 & REL-08: Gateway Domain + Canary Route + NGINX Render
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gateway/domains", adminTok, map[string]any{
		"id": "dom-api", "domain": "api.opsdock.local", "tlsMode": "acme",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create domain failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gateway/routes", adminTok, map[string]any{
		"domainId": "dom-api", "pathPrefix": "/v1/orders", "upstreamSvc": "order-api-stable:8080", "canaryWeight": 20, "canarySvc": "order-api-canary:8080",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create route failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/gateway/nginx-preview", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "api.opsdock.local") || !strings.Contains(string(raw), "canary 20%") {
		t.Fatalf("nginx preview mismatch: %d %s", resp.StatusCode, raw)
	}

	// 7. CI-04..07, REL-09 (Freeze Window), REL-10 (Drift), CAT-06 (Authz-Filtered Global Search)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/pipelines", adminTok, map[string]any{
		"id": "pipe-order", "name": "Order Build", "repoUrl": "https://git.local/order", "buildCommand": "go build ./...", "outputType": "artifact.oci", "retentionMax": 10,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create pipeline failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/pipelines/pipe-order/runs", adminTok, map[string]any{"commitSha": "deadbeef1234"})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"sbomVerified":true`) || !strings.Contains(string(raw), `"artifactDigest":"sha256:`) {
		t.Fatalf("trigger builtin CI run failed: %d %s", resp.StatusCode, raw)
	}

	now := time.Now().UTC()
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/change-windows", adminTok, map[string]any{
		"name": "Double-11 Freeze", "kind": "freeze", "environment": "prod", "startsAt": now.Add(-time.Hour), "endsAt": now.Add(time.Hour), "reason": "peak traffic",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create freeze window failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/change-windows/check?environment=prod", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"frozen":true`) {
		t.Fatalf("expected prod frozen=true, got %d %s", resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/drift/tgt-prod-secret", adminTok, map[string]any{
		"expected": map[string]string{"appImage": "v9.9.9"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"drifted":true`) {
		t.Fatalf("expected drift detected, got %d %s", resp.StatusCode, raw)
	}

	// Global search: admin sees tgt-prod-secret, operator (without authz) sees 0 hits for it!
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/search?q=prod-secret", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "tgt-prod-secret") {
		t.Fatalf("admin global search should find tgt-prod-secret: %s", raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/search?q=prod-secret", opTok, nil)
	if resp.StatusCode != 200 || strings.Contains(string(raw), "tgt-prod-secret") {
		t.Fatalf("unauthorized operator global search leaked tgt-prod-secret: %s", raw)
	}
}

func TestP1_FullSuite_SQLite(t *testing.T) {
	runP1FullSuite(t, "sqlite", "")
}

func TestP1_FullSuite_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_P1_TEST_PG_DSN"
	t.Setenv(envKey, pg.DSN)
	// Run Goose migrations first (server/postgres mode expects explicit migration)
	ctx := context.Background()
	pgStore, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatalf("pg open: %v", err)
	}
	if err := pgStore.Migrate(ctx); err != nil {
		t.Fatalf("pg migrate: %v", err)
	}
	_ = pgStore.Close()
	runP1FullSuite(t, "postgres", envKey)
}

// TestP1_FeishuApprovalPlugin_HTTPAndHMAC verifies IAM-11 Feishu OA protocol client and HMAC webhook signature checks.
func TestP1_FeishuApprovalPlugin_HTTPAndHMAC(t *testing.T) {
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/approval/v4/instances":
			_, _ = fmt.Fprint(w, `{"data":{"instance_code":"FS-INST-001","deep_link":"https://applink.feishu.cn/client/approval/FS-INST-001"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/open-apis/approval/v4/instances/FS-INST-001":
			_, _ = fmt.Fprint(w, `{"data":{"status":"APPROVED","approver_id":"ou_approver_1","reason":"LGTM"}}`)
		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/approval/v4/instances/FS-INST-001/cancel":
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)

	secret := "feishu-encrypt-key-secret"
	cli := feishu.NewClient(srv.URL, "t-token", secret)
	extID, link, err := cli.Create(ctx, ports.ApprovalRequest{PlanID: "plan-1", PlanDigest: "sha256:abc", ApplicantID: "u-1", Targets: []string{"prod-a"}})
	if err != nil || extID != "FS-INST-001" || !strings.Contains(link, "feishu") {
		t.Fatalf("feishu create failed: extID=%s link=%s err=%v", extID, link, err)
	}
	st, appr, _, err := cli.GetStatus(ctx, extID)
	if err != nil || st != ports.ApprovalApproved || appr != "ou_approver_1" {
		t.Fatalf("feishu get status failed: st=%s appr=%s err=%v", st, appr, err)
	}

	payload := []byte(`{"header":{"event_id":"ev-fs-99"},"event":{"instance_code":"FS-INST-001","status":"APPROVED","approver_id":"ou_approver_1"}}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))

	evID, instID, evSt, _, err := cli.VerifyEvent(ctx, map[string]string{"X-Lark-Signature": sig}, payload)
	if err != nil || evID != "ev-fs-99" || instID != "FS-INST-001" || evSt != ports.ApprovalApproved {
		t.Fatalf("feishu verify valid webhook failed: %v", err)
	}
	if _, _, _, _, err := cli.VerifyEvent(ctx, map[string]string{"X-Lark-Signature": "bad-sig"}, payload); err == nil {
		t.Fatal("expected error for invalid Feishu HMAC signature")
	}
	if err := cli.Cancel(ctx, extID); err != nil {
		t.Fatalf("feishu cancel failed: %v", err)
	}
}
