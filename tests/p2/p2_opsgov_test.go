package p2_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

func runP2OpsGovSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()
	bizSQLite := filepath.Join(tmp, "biz.db")
	t.Setenv("TEST_OPSGOV_SQLITE_DSN", bizSQLite)
	t.Setenv("TEST_VENDOR_SECRET", "sk-dummy")

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-opsgov-test",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    storageCfg,
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{"catalog", "materials", "templates", "approvals", "releases", "gateway", "governance", "database", "datasource.sqlite", "ops", "job.shell", "opsgov"},
		},
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })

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

	// 1. CAT-07: Active gateway route blocks service decommission (409), clean service succeeds (200)
	resp, raw := doJSON(t, http.MethodPost, ts.URL+"/api/v1/gateway/domains", tok, map[string]any{
		"id": "dom-1", "hostname": "order.local", "environment": "prod",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create domain failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/gateway/routes", tok, map[string]any{
		"id": "rt-order", "domainId": "dom-1", "pathPrefix": "/orders", "upstreamSvc": "order-api:8080", "status": "active",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create route failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/lifecycles", tok, map[string]any{
		"serviceId": "order-api", "costCenter": "CC-1001", "purpose": "core checkout", "retentionDays": 90,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("upsert lifecycle failed: %d %s", resp.StatusCode, raw)
	}
	// Blocked by active route!
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/lifecycles/order-api/decommission", tok, nil)
	if resp.StatusCode != 409 || !strings.Contains(string(raw), "gateway_route:rt-order") {
		t.Fatalf("expected 409 blocked decommission for active route, got %d %s", resp.StatusCode, raw)
	}
	// Clean service with zero routes/dependents succeeds
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/lifecycles/legacy-worker/decommission", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"decommissioned"`) {
		t.Fatalf("expected 200 decommissioned for legacy-worker, got %d %s", resp.StatusCode, raw)
	}

	// 2. CAT-08: Ephemeral PR env create + reclaim with retained audit record
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/ephemeral-envs", tok, map[string]any{
		"branch": "feat/pr-418", "prNumber": 418,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create ephemeral env failed: %d %s", resp.StatusCode, raw)
	}
	var eph ports.EphemeralEnv
	_ = json.Unmarshal(raw, &eph)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/ephemeral-envs/"+eph.ID+"/reclaim", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("reclaim ephemeral env failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/opsgov/ephemeral-envs", tok, nil)
	if !strings.Contains(string(raw), `"status":"reclaimed"`) {
		t.Fatalf("expected reclaimed status retained in list: %s", raw)
	}

	// 3. OPS-07: Missed dangerous cron job enters pending_confirmation (never auto-catches up)
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/scheduled-jobs", tok, map[string]any{
		"id": "cron-purge", "name": "DB Purge", "cronExpr": "0 3 * * *", "timezone": "Asia/Shanghai", "templateId": "tpl-purge", "dangerous": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create cron job failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/scheduled-jobs/cron-purge/missed", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"pending_confirmation"`) {
		t.Fatalf("expected pending_confirmation for missed dangerous cron, got %d %s", resp.StatusCode, raw)
	}

	// 4. OPS-08: Controlled file distribution blocks path traversal & /etc/shadow (403), verifies SHA-256 on valid path
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/file-distributions", tok, map[string]any{
		"targetHost": "host-1", "destPath": "/opt/app/../../etc/passwd", "content": "bad",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for path traversal, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/file-distributions", tok, map[string]any{
		"targetHost": "host-1", "destPath": "/etc/shadow", "content": "bad",
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 for protected /etc/shadow, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/file-distributions", tok, map[string]any{
		"targetHost": "host-1", "destPath": "/opt/opsdock/app.conf", "content": "mode=prod\n",
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"verified":true`) {
		t.Fatalf("expected verified file distribution, got %d %s", resp.StatusCode, raw)
	}

	// 5. DB-09: Live diagnostics & 2-step confirmed session kill
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/datasources", tok, map[string]any{
		"id": "ds-diag-1", "name": "Local SQLite", "engine": "sqlite", "dsnRef": "env:TEST_OPSGOV_SQLITE_DSN", "readOnlyAllowed": true, "environment": "staging",
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create datasource failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/opsgov/db-diagnostics/ds-diag-1", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "sqlite-main") {
		t.Fatalf("db diagnostics failed: %d %s", resp.StatusCode, raw)
	}
	// Mismatched confirmation must fail (400)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/db-diagnostics/ds-diag-1/terminate", tok, map[string]any{
		"sessionId": "4821", "confirmSessionId": "9999",
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 on mismatched confirmSessionId, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/db-diagnostics/ds-diag-1/terminate", tok, map[string]any{
		"sessionId": "4821", "confirmSessionId": "4821",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"terminated":true`) {
		t.Fatalf("confirmed db terminate failed: %d %s", resp.StatusCode, raw)
	}

	// 6. GW-06: OpenAPI breaking-change detection lists removed required fields & consumers
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/api-contracts", tok, map[string]any{
		"serviceId": "order-api", "version": "1.0.0", "requiredFields": []string{"orderId", "amount", "currency"}, "consumers": []string{"billing-bot", "mobile-app"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("publish v1 contract failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/api-contracts", tok, map[string]any{
		"serviceId": "order-api", "version": "2.0.0", "requiredFields": []string{"orderId", "amount"},
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), "REMOVED required field: currency") || !strings.Contains(string(raw), "billing-bot") {
		t.Fatalf("expected breaking change detection, got %d %s", resp.StatusCode, raw)
	}

	// 7. GW-08: 3rd-party API rejects plaintext credRef (400) & flags expiring_soon
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/third-party-apis", tok, map[string]any{
		"serviceId": "pay-api", "vendor": "Stripe", "credRef": "sk_live_plaintext", "dailyQuota": 1000,
	})
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for plaintext 3rd-party API key, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/third-party-apis", tok, map[string]any{
		"serviceId": "pay-api", "vendor": "Stripe", "credRef": "env:TEST_VENDOR_SECRET", "dailyQuota": 1000, "usedQuota": 200,
		"keyExpiresAt": time.Now().UTC().Add(10 * 24 * time.Hour),
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"status":"expiring_soon"`) {
		t.Fatalf("expected expiring_soon 3rd-party API status, got %d %s", resp.StatusCode, raw)
	}

	// 8. RUN-09 & RUN-12: Helm snapshot diff & K8s node drain PDB guard
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/helm/diff", tok, map[string]any{
		"chart": "order-api", "version": "1.4.0", "valuesYaml": "replicas: 3", "hooks": []string{"pre-upgrade-db-migrate"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "pre-upgrade-db-migrate") {
		t.Fatalf("helm diff failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/opsgov/k8s/node-maintenance", tok, map[string]any{
		"nodeName": "node-az1-01",
		"workloads": []map[string]any{
			{"serviceId": "order-api", "replicas": 1, "minAvailable": 1},
		},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"safeToDrain":false`) || !strings.Contains(string(raw), "order-api") {
		t.Fatalf("expected unsafe node drain block, got %d %s", resp.StatusCode, raw)
	}
}

func TestP2OpsGov_SQLite(t *testing.T) {
	runP2OpsGovSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestP2OpsGov_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_OPSGOV_PG_DSN"
	t.Setenv(envKey, pg.DSN)
	ctx := context.Background()
	st, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	runP2OpsGovSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:" + envKey})
}
