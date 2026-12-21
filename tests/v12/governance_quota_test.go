package v12_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/access"
	"example.com/opsdock/internal/modules/rbacconsole"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

func doJSON(t *testing.T, method, url, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, raw
}

func baseV12Config(driver, dataDir, dsnRef string) kernel.Config {
	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		Edition:       "enterprise",
		InstanceID:    "v12-test",
		Roles:         []string{"api", "scheduler", "worker"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0", RateLimitPerMin: 5000},
		Storage:       kernel.StorageConfig{Driver: driver, DataDir: dataDir, DSNRef: dsnRef},
		Identity:      kernel.IdentityConfig{Provider: "local-pairing"},
		Jobs:          kernel.JobsConfig{Concurrency: 2, LeaseSec: 30},
		Plugins: kernel.PluginsConfig{
			Enabled: kernel.ExpandEditionPlugins("enterprise", "local"),
		},
		Sandbox: kernel.SandboxConfig{StateDir: filepath.Join(dataDir, "sandbox")},
		Cluster: kernel.ClusterConfig{NodeID: "v12-node-1", ConfigEpoch: 1},
	}
	return cfg
}

func TestV12_QuotaDisabled_ZeroFactoryCalls(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfg := baseV12Config("sqlite", tmp, "")
	var filtered []string
	for _, p := range cfg.Plugins.Enabled {
		if p != "quota" {
			filtered = append(filtered, p)
		}
	}
	cfg.Plugins.Enabled = filtered

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	if got := app.Plugins.FactoryCalls("quota"); got != 0 {
		t.Fatalf("expected FactoryCalls(quota)==0 when disabled, got %d", got)
	}

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)
	code, _ := app.Identity.RotatePairingToken()
	adminTok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", adminTok, nil)
	if resp.StatusCode != 200 || strings.Contains(string(raw), `"quota.control"`) {
		t.Fatalf("quota.control should not be advertised when disabled: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/quotas", adminTok, nil)
	if resp.StatusCode != 503 || !strings.Contains(string(raw), "CAPABILITY_DISABLED") {
		t.Fatalf("expected 503 CAPABILITY_DISABLED on /api/v1/quotas when disabled, got %d %s", resp.StatusCode, raw)
	}
}

func runGovernanceAndQuotaSuite(t *testing.T, driver, dataDir, dsnRef string) {
	ctx := context.Background()
	cfg := baseV12Config(driver, dataDir, dsnRef)
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp(%s) failed: %v", driver, err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

	ts := httptest.NewServer(app.HTTP.Handler())
	t.Cleanup(ts.Close)

	code, _ := app.Identity.RotatePairingToken()
	adminTok, _, _, err := app.Identity.ExchangePairingCode(ctx, code, "default")
	if err != nil {
		t.Fatal(err)
	}

	// 1. Unified ActionCatalog <-> Capabilities parity
	groups := rbacconsole.ActionCatalog()
	catSet := map[string]bool{}
	for _, g := range groups {
		for _, a := range g.Actions {
			catSet[a] = true
		}
	}
	for _, ca := range ports.CanonicalActions() {
		if !catSet[ca.Action] {
			t.Fatalf("canonical action %q missing from rbacconsole.ActionCatalog()", ca.Action)
		}
	}
	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"quota.control"`) || !strings.Contains(string(raw), `"db.ticket.submit"`) {
		t.Fatalf("[%s] expected unified capabilities with quota.control & db.ticket.submit, got %d %s", driver, resp.StatusCode, raw)
	}

	// 2. Workspace Edition Override reflected in /api/v1/capabilities + MaxTargets QUOTA_EXCEEDED (422)
	resp, raw = doJSON(t, http.MethodPut, ts.URL+"/api/v1/edition/workspaces/ws-personal", adminTok, map[string]any{
		"edition": "personal", "maxTargets": 1, "maxUsers": 1, "reason": "personal workspace cap",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("[%s] upsert workspace override failed: %d %s", driver, resp.StatusCode, raw)
	}
	wsAdminTok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{
		ID: "ws-admin", Name: "WS Admin", WorkspaceID: "ws-personal", Roles: []string{"owner"}, IsAdmin: true,
	}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", wsAdminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"edition":"personal"`) || strings.Contains(string(raw), `"ecosystem.center"`) {
		t.Fatalf("[%s] workspace edition override not reflected in capabilities: %d %s", driver, resp.StatusCode, raw)
	}
	// First target succeeds; second target hits HTTP 422 QUOTA_EXCEEDED (distinct from 429 RATE_LIMITED)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", wsAdminTok, map[string]any{
		"id": "T-WS-1", "name": "T-WS-1", "projectId": "default", "environment": "staging", "deployer": "deploy.sandbox",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create 1st target failed: %d %s", driver, resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", wsAdminTok, map[string]any{
		"id": "T-WS-2", "name": "T-WS-2", "projectId": "default", "environment": "staging", "deployer": "deploy.sandbox",
	})
	if resp.StatusCode != 422 || !strings.Contains(string(raw), `"QUOTA_EXCEEDED"`) || strings.Contains(string(raw), `"RATE_LIMITED"`) {
		t.Fatalf("[%s] expected 422 QUOTA_EXCEEDED on 2nd target, got %d %s", driver, resp.StatusCode, raw)
	}

	// 3. Quota plugin: release_blast_radius ceiling blocks multi-target release plan with 422 QUOTA_EXCEEDED
	resp, raw = doJSON(t, http.MethodPut, ts.URL+"/api/v1/quotas", adminTok, map[string]any{
		"scopeType": "workspace", "scopeId": "default", "resource": "release_blast_radius", "limitValue": 1, "reason": "canary max 1 target",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("[%s] upsert blast radius quota failed: %d %s", driver, resp.StatusCode, raw)
	}
	// Seed service, 2 targets, 1 OCI material + version
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/services", adminTok, map[string]any{
		"id": "svc-gov", "name": "svc-gov", "projectId": "default", "owner": "team-sre", "tier": "P0",
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "T-GOV-1", "name": "T-GOV-1", "projectId": "default", "environment": "prod", "deployer": "deploy.sandbox", "isProduction": true,
		"facts": map[string]any{"hpaManaged": true},
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "T-GOV-2", "name": "T-GOV-2", "projectId": "default", "environment": "staging", "deployer": "deploy.sandbox",
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/materials", adminTok, map[string]any{
		"id": "mat-gov-img", "name": "mat-gov-img", "projectId": "default", "typeId": "artifact.oci",
	})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/materials/mat-gov-img/versions", adminTok, map[string]any{
		"id": "v1", "digest": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		"metadata": map[string]any{"repository": "registry.local/svc-gov", "tag": "1.0.0"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create material version failed: %d %s", driver, resp.StatusCode, raw)
	}
	var mv ports.MaterialVersion
	_ = json.Unmarshal(raw, &mv)
	twoTargetSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-gov", "unit": "api",
		"materials": []any{map[string]any{"name": "app", "type": "artifact.oci", "materialId": "mat-gov-img", "versionId": mv.ID}},
		"targets": []any{
			map[string]any{"id": "T-GOV-1", "bindingRevision": 1},
			map[string]any{"id": "T-GOV-2", "bindingRevision": 1},
		},
		"release": map[string]any{
			"batches":          []any{map[string]any{"targets": []string{"T-GOV-1", "T-GOV-2"}}},
			"onHealthFailure":  "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target",
		},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": twoTargetSpec})
	if resp.StatusCode != 422 || !strings.Contains(string(raw), "QUOTA_EXCEEDED") {
		t.Fatalf("[%s] expected 422 QUOTA_EXCEEDED for blast radius 2>1, got %d %s", driver, resp.StatusCode, raw)
	}
	// Raise blast radius limit to 4
	_, _ = doJSON(t, http.MethodPut, ts.URL+"/api/v1/quotas", adminTok, map[string]any{
		"scopeType": "workspace", "scopeId": "default", "resource": "release_blast_radius", "limitValue": 4,
	})

	// 4. HPA Guard blocks manual replicas override on hpaManaged=true target
	hpaSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-gov", "unit": "api",
		"materials": []any{map[string]any{"name": "app", "type": "artifact.oci", "materialId": "mat-gov-img", "versionId": mv.ID}},
		"targets": []any{
			map[string]any{"id": "T-GOV-1", "bindingRevision": 1, "overrides": map[string]any{"replicas": 5}},
		},
		"release": map[string]any{
			"batches":          []any{map[string]any{"targets": []string{"T-GOV-1"}}},
			"onHealthFailure":  "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target",
		},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": hpaSpec})
	if resp.StatusCode != 409 || !strings.Contains(string(raw), "hpaManaged") {
		t.Fatalf("[%s] expected 409 HPA conflict guard, got %d %s", driver, resp.StatusCode, raw)
	}

	// Clean single-target prod plan (no replicas override)
	prodSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-gov", "unit": "api",
		"materials": []any{map[string]any{"name": "app", "type": "artifact.oci", "materialId": "mat-gov-img", "versionId": mv.ID}},
		"targets": []any{
			map[string]any{"id": "T-GOV-1", "bindingRevision": 1},
		},
		"release": map[string]any{
			"batches":          []any{map[string]any{"targets": []string{"T-GOV-1"}}},
			"onHealthFailure":  "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target",
		},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": prodSpec})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] expected valid prod plan, got %d %s", driver, resp.StatusCode, raw)
	}
	var prodPlan ports.ReleasePlan
	_ = json.Unmarshal(raw, &prodPlan)

	// 5. Freeze Window Hook blocks release Submit on prod
	now := time.Now().UTC()
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/change-windows", adminTok, map[string]any{
		"id": "cw-prod-freeze", "name": "Peak Freeze", "kind": "freeze", "environment": "prod",
		"startsAt": now.Add(-time.Hour).Format(time.RFC3339), "endsAt": now.Add(time.Hour).Format(time.RFC3339), "reason": "peak traffic",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create change window failed: %d %s", driver, resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/releases", adminTok, map[string]any{
		"planId": prodPlan.ID, "planDigest": prodPlan.PlanDigest,
	})
	if resp.StatusCode != 409 || !strings.Contains(string(raw), "freeze window") {
		t.Fatalf("[%s] expected freeze window 409 block, got %d %s", driver, resp.StatusCode, raw)
	}

	// 6. SLO Error Budget Exhaustion blocks staging release too
	stgSpec := map[string]any{
		"apiVersion": "opsdock/v1", "kind": "ReleaseBundle", "service": "svc-gov", "unit": "api",
		"materials": []any{map[string]any{"name": "app", "type": "artifact.oci", "materialId": "mat-gov-img", "versionId": mv.ID}},
		"targets": []any{
			map[string]any{"id": "T-GOV-2", "bindingRevision": 1},
		},
		"release": map[string]any{
			"batches":          []any{map[string]any{"targets": []string{"T-GOV-2"}}},
			"onHealthFailure":  "pause", "onMissingMetrics": "pause", "rollbackScope": "affected-target",
		},
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{"spec": stgSpec})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create stg plan failed: %d %s", driver, resp.StatusCode, raw)
	}
	var stgPlan ports.ReleasePlan
	_ = json.Unmarshal(raw, &stgPlan)

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/slos", adminTok, map[string]any{
		"id": "slo-gov-1", "serviceId": "svc-gov", "targetAvailability": 99.9, "budgetRemainingPct": 0, "trafficState": "normal",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create exhausted SLO failed: %d %s", driver, resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/releases", adminTok, map[string]any{
		"planId": stgPlan.ID, "planDigest": stgPlan.PlanDigest,
	})
	if resp.StatusCode != 409 || !strings.Contains(string(raw), "SLO error budget") {
		t.Fatalf("[%s] expected SLO error budget 409 block, got %d %s", driver, resp.StatusCode, raw)
	}
	// Restore SLO budget so we can test Multi-Stage Approval Policy next
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/slos", adminTok, map[string]any{
		"id": "slo-gov-1", "serviceId": "svc-gov", "targetAvailability": 99.9, "budgetRemainingPct": 50, "trafficState": "normal",
	})

	// 7. Multi-Stage Approval Policy Hook forces approvalRequired=true and syncs quorum to ApprovalRecord
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approval-policies", adminTok, map[string]any{
		"id": "pol-stg-2", "name": "Staging 2-Sign", "environment": "staging", "serviceTier": "P0",
		"action": "release.submit", "mode": "multi_countersign", "requiredApprovals": 2, "approverRoles": []string{"approver"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create approval policy failed: %d %s", driver, resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/release-plans", adminTok, map[string]any{
		"spec": stgSpec, "approvalProvider": "approval.sandbox",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create policy-gated plan failed: %d %s", driver, resp.StatusCode, raw)
	}
	var gatedPlan ports.ReleasePlan
	_ = json.Unmarshal(raw, &gatedPlan)
	if !gatedPlan.ApprovalRequired {
		t.Fatalf("[%s] expected approvalPolicyHook to enforce approvalRequired=true", driver)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/releases", adminTok, map[string]any{
		"planId": gatedPlan.ID, "planDigest": gatedPlan.PlanDigest,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] submit gated plan failed: %d %s", driver, resp.StatusCode, raw)
	}
	var gatedRel ports.Release
	_ = json.Unmarshal(raw, &gatedRel)
	if gatedRel.Status != ports.ReleasePendingApproval || gatedRel.ApprovalID == "" {
		t.Fatalf("[%s] expected pending_approval release, got %+v", driver, gatedRel)
	}
	// Self-vote blocked even if client attempts to spoof applicantId!
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/"+gatedRel.ApprovalID+"/votes", adminTok, map[string]any{
		"applicantId": "spoofed-other", "decision": "approved", "comment": "self-try", "requiredApprovals": 2,
	})
	if resp.StatusCode != 403 {
		t.Fatalf("[%s] expected 403 blocking self-vote despite spoofed applicantId, got %d", driver, resp.StatusCode)
	}
	// Two distinct approvers reach quorum -> approval status promoted to approved!
	for _, vid := range []string{"approver-1", "approver-2"} {
		_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{
			ID: "pol-vote-" + vid, WorkspaceID: "default", Subject: vid, ProjectID: "*", TargetID: "*", Action: "approval.decide", Effect: "allow",
		})
		vtok, _, _ := app.Identity.IssueSession(ctx, kernel.Principal{ID: vid, Name: vid, WorkspaceID: "default", Roles: []string{"approver"}}, time.Hour)
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/"+gatedRel.ApprovalID+"/votes", vtok, map[string]any{
			"decision": "approved", "comment": "LGTM", "requiredApprovals": 2,
		})
		if resp.StatusCode != 200 {
			t.Fatalf("[%s] vote by %s failed: %d %s", driver, vid, resp.StatusCode, raw)
		}
	}
	apprRec, err := app.Store.GetApproval(ctx, "default", gatedRel.ApprovalID)
	if err != nil || apprRec.Status != ports.ApprovalApproved {
		t.Fatalf("[%s] expected approval status promoted to approved after 2 votes, got %+v err=%v", driver, apprRec, err)
	}

	// 8. Role-Based Dynamic SQL Masking (EnterpriseIAMStore) & SQL Ticket RBAC Authz
	bizPath := filepath.Join(t.TempDir(), "v12_biz.db")
	bizDB, err := sql.Open("sqlite", bizPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = bizDB.Exec(`CREATE TABLE customers (id INTEGER PRIMARY KEY, name TEXT, phone TEXT, email TEXT); INSERT INTO customers VALUES (1,'Alice','13800138000','alice@example.com');`)
	_ = bizDB.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("V12_BIZ_SQLITE_DSN", bizPath)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources", adminTok, map[string]any{
		"id": "ds-v12", "name": "Customers", "engine": "sqlite", "dsnRef": "env:V12_BIZ_SQLITE_DSN",
		"readOnlyAllowed": true, "allowedTables": []string{"customers"}, "sensitiveCols": []string{"phone"}, "environment": "prod",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("[%s] create datasource failed: %d %s", driver, resp.StatusCode, raw)
	}
	// Configure dynamic role mask policies: auditor unmasks phone; operator additionally masks email
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/iam/mask-policies", adminTok, map[string]any{
		"roleName": "auditor", "tablePattern": "customers", "columnPattern": "phone", "maskMode": "unmask", "reason": "compliance audit",
	})
	_, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/iam/mask-policies", adminTok, map[string]any{
		"roleName": "operator", "tablePattern": "customers", "columnPattern": "email", "maskMode": "mask", "reason": "hide pii email",
	})
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{ID: "pol-aud-db", WorkspaceID: "default", Subject: "aud-1", ProjectID: "*", TargetID: "*", Action: "db.query", Effect: "allow"})
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{ID: "pol-op-db", WorkspaceID: "default", Subject: "op-1", ProjectID: "*", TargetID: "*", Action: "db.query", Effect: "allow"})
	audTok, _, _ := app.Identity.IssueSession(ctx, kernel.Principal{ID: "aud-1", Name: "Auditor", WorkspaceID: "default", Roles: []string{"auditor"}}, time.Hour)
	opTok, _, _ := app.Identity.IssueSession(ctx, kernel.Principal{ID: "op-1", Name: "Operator", WorkspaceID: "default", Roles: []string{"operator"}}, time.Hour)

	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-v12/query", audTok, map[string]any{
		"sql": "SELECT name, phone, email FROM customers", "maxRows": 10,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "13800138000") {
		t.Fatalf("[%s] expected auditor unmask policy to reveal phone, got %d %s", driver, resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources/ds-v12/query", opTok, map[string]any{
		"sql": "SELECT name, phone, email FROM customers", "maxRows": 10,
	})
	if resp.StatusCode != 200 || strings.Contains(string(raw), "13800138000") || strings.Contains(string(raw), "alice@example.com") {
		t.Fatalf("[%s] expected operator dynamic policy to mask both phone and email, got %d %s", driver, resp.StatusCode, raw)
	}
	// Unauthorized SQL ticket submit blocked with 403
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/sql-tickets", opTok, map[string]any{
		"dataSourceId": "ds-v12", "sqlText": "UPDATE customers SET name='Bob' WHERE id=1",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("[%s] expected 403 for unauthorized SQL ticket submit, got %d", driver, resp.StatusCode)
	}

	// 9. JIT Temp Grant Instant Cache Invalidation & Multi-Workspace Auto Reaper
	customAdmin := kernel.Principal{ID: "ws2-admin", WorkspaceID: "ws-jit-custom", IsAdmin: true}
	customUser := kernel.Principal{ID: "ws2-bob", WorkspaceID: "ws-jit-custom", Roles: []string{"viewer"}}
	accRaw, ok := app.Ports.Lookup("access.service")
	if !ok {
		t.Fatal("access.service missing")
	}
	accSvc := accRaw.(*access.Service)
	// Warm authz cache for ws-jit-custom (denied initially)
	dec, _ := app.Authz.Authorize(ctx, kernel.AuthzRequest{Principal: customUser, WorkspaceID: "ws-jit-custom", ProjectID: "*", TargetID: "T-CUSTOM", Action: "release.execute"})
	if dec.Allowed {
		t.Fatalf("[%s] expected initial deny for ws2-bob", driver)
	}
	epochBefore := app.Authz.Stats().Epoch
	if _, err := accSvc.Grant(ctx, customAdmin, access.GrantInput{
		ProjectID: "*", PrincipalID: "ws2-bob", TargetID: "T-CUSTOM", Action: "release.execute", Reason: "urgent debug", TTLSeconds: 1,
	}); err != nil {
		t.Fatalf("[%s] temp grant failed: %v", driver, err)
	}
	if app.Authz.Stats().Epoch <= epochBefore {
		t.Fatalf("[%s] expected instant authz cache epoch invalidation on temp grant", driver)
	}
	dec, _ = app.Authz.Authorize(ctx, kernel.AuthzRequest{Principal: customUser, WorkspaceID: "ws-jit-custom", ProjectID: "*", TargetID: "T-CUSTOM", Action: "release.execute"})
	if !dec.Allowed {
		t.Fatalf("[%s] expected instant allow after temp grant", driver)
	}
	// Multi-workspace reaper reclaims expired grant in non-default workspace ws-jit-custom
	reclaimed, err := accSvc.ReclaimAllExpired(ctx, time.Now().UTC().Add(5*time.Second))
	if err != nil || reclaimed < 1 {
		t.Fatalf("[%s] expected ReclaimAllExpired to reclaim custom workspace grant, got n=%d err=%v", driver, reclaimed, err)
	}
	dec, _ = app.Authz.Authorize(ctx, kernel.AuthzRequest{Principal: customUser, WorkspaceID: "ws-jit-custom", ProjectID: "*", TargetID: "T-CUSTOM", Action: "release.execute"})
	if dec.Allowed {
		t.Fatalf("[%s] expected immediate deny after multi-workspace expiry reclamation", driver)
	}
}

func TestV12_GovernanceClosureAndQuota_SQLite(t *testing.T) {
	runGovernanceAndQuotaSuite(t, "sqlite", t.TempDir(), "")
}

func TestV12_GovernanceClosureAndQuota_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	st, err := postgres.Open(context.Background(), pg.DSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate pg: %v", err)
	}
	_ = st.Close()
	t.Setenv("TEST_V12_PG_DSN", pg.DSN)
	runGovernanceAndQuotaSuite(t, "postgres", t.TempDir(), "env:TEST_V12_PG_DSN")
}
