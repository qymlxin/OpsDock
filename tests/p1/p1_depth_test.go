package p1_test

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

func runP1DepthSuite(t *testing.T, driver, dsnEnv string) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p1-depth-" + driver,
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: driver, DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{
				"catalog", "materials", "templates", "approvals", "releases",
				"artifact.oci", "config.yaml",
				"deploy.sandbox", "approval.sandbox",
				"governance",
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
	appr1Tok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{ID: "approver-1", Name: "Appr1", WorkspaceID: "default", IsAdmin: true}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	appr2Tok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{ID: "approver-2", Name: "Appr2", WorkspaceID: "default", IsAdmin: true}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Capabilities advertise governance.center
	resp, raw := doJSON(t, http.MethodGet, ts.URL+"/api/v1/capabilities", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "governance.center") {
		t.Fatalf("expected governance.center capability, got %d %s", resp.StatusCode, raw)
	}

	// 2. CAT-05: Resource dependency graph & transitive blast-radius impact analysis
	// checkout-bff -> order-api -> ds-orders-db (and payment-worker -> ds-orders-db)
	for _, rel := range []map[string]any{
		{"fromKind": "service", "fromId": "order-api", "toKind": "datasource", "toId": "ds-orders-db", "relationType": "depends_on"},
		{"fromKind": "service", "fromId": "payment-worker", "toKind": "datasource", "toId": "ds-orders-db", "relationType": "depends_on"},
		{"fromKind": "service", "fromId": "checkout-bff", "toKind": "service", "toId": "order-api", "relationType": "calls"},
	} {
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/topology/relations", adminTok, rel)
		if resp.StatusCode != 201 {
			t.Fatalf("create relation failed: %d %s", resp.StatusCode, raw)
		}
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/topology/impact?kind=datasource&id=ds-orders-db", adminTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("impact analysis failed: %d %s", resp.StatusCode, raw)
	}
	var imp ports.ImpactReport
	_ = json.Unmarshal(raw, &imp)
	if imp.DirectCount != 2 || imp.TotalCount != 3 || !strings.Contains(string(raw), "checkout-bff") {
		t.Fatalf("expected direct=2 total=3 (including transitive checkout-bff), got %+v raw=%s", imp, raw)
	}

	// 3. IAM-09: Multi-stage approval policy chain & distinct countersign voting
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approval-policies", adminTok, map[string]any{
		"name": "Prod P0 Dual Countersign", "environment": "prod", "serviceTier": "P0", "action": "release.execute",
		"mode": "multi_countersign", "requiredApprovals": 2, "approverRoles": []string{"sre-lead", "service-owner"},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create approval policy failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approval-policies/evaluate", adminTok, map[string]any{
		"environment": "prod", "serviceTier": "P0", "action": "release.execute",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"mode":"multi_countersign"`) || !strings.Contains(string(raw), `"requiredApprovals":2`) {
		t.Fatalf("policy eval mismatch: %d %s", resp.StatusCode, raw)
	}
	// Self-vote blocked (403)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/apr-cs-1/votes", appr1Tok, map[string]any{
		"applicantId": "approver-1", "decision": "approved", "requiredApprovals": 2,
	})
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 on applicant self-vote, got %d", resp.StatusCode)
	}
	// Approver 1 votes -> quorum NOT yet reached
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/apr-cs-1/votes", appr1Tok, map[string]any{
		"applicantId": "dev-author", "decision": "approved", "requiredApprovals": 2,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"quorumReached":false`) {
		t.Fatalf("expected quorumReached=false after 1st vote, got %d %s", resp.StatusCode, raw)
	}
	// Duplicate vote by Approver 1 rejected (409)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/apr-cs-1/votes", appr1Tok, map[string]any{
		"applicantId": "dev-author", "decision": "approved", "requiredApprovals": 2,
	})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 on duplicate vote, got %d", resp.StatusCode)
	}
	// Distinct Approver 2 votes -> quorumReached=true!
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/approvals/apr-cs-1/votes", appr2Tok, map[string]any{
		"applicantId": "dev-author", "decision": "approved", "requiredApprovals": 2,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"quorumReached":true`) {
		t.Fatalf("expected quorumReached=true after 2nd distinct vote, got %d %s", resp.StatusCode, raw)
	}

	// 4. OBS-05: Alert deduplication, maintenance silence suppression & ack
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/alerts/webhook", adminTok, map[string]any{
		"fingerprint": "fp-5xx-burst", "targetId": "T-PROD-A", "severity": "critical", "summary": "HTTP 5xx > 5%",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("ingest alert 1 failed: %d %s", resp.StatusCode, raw)
	}
	// Repeat same fingerprint -> repeatCount increments to 2
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/alerts/webhook", adminTok, map[string]any{
		"fingerprint": "fp-5xx-burst", "targetId": "T-PROD-A", "severity": "critical", "summary": "HTTP 5xx > 5%",
	})
	var alt ports.AlertIncident
	_ = json.Unmarshal(raw, &alt)
	if alt.RepeatCount != 2 || alt.Status != "firing" {
		t.Fatalf("expected deduped repeatCount=2 firing, got %+v", alt)
	}
	// Create active maintenance silence for T-MAINT-B
	now := time.Now().UTC()
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/alerts/silences", adminTok, map[string]any{
		"targetId": "T-MAINT-B", "reason": "scheduled kernel patch", "startsAt": now.Add(-time.Minute), "endsAt": now.Add(time.Hour),
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create silence failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/alerts/webhook", adminTok, map[string]any{
		"fingerprint": "fp-maint-cpu", "targetId": "T-MAINT-B", "severity": "warning", "summary": "CPU spike during patch",
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"silenced"`) {
		t.Fatalf("expected alert automatically silenced by active window, got %d %s", resp.StatusCode, raw)
	}
	// Ack firing alert
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/alerts/"+alt.ID+"/ack", adminTok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("ack alert failed: %d", resp.StatusCode)
	}

	// 5. PLT-05: Platform Self-Monitoring Metrics
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/admin/platform-metrics", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"storageDriver":"`+driver+`"`) || !strings.Contains(string(raw), `"firingAlerts":0`) {
		t.Fatalf("unexpected platform metrics: %d %s", resp.StatusCode, raw)
	}

	// 6. RUN-03: Workload scale & restart with HPA conflict guard
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/targets", adminTok, map[string]any{
		"id": "tgt-hpa-owned", "projectId": "default", "name": "order-api", "environment": "prod",
		"deployer": "deploy.sandbox", "facts": map[string]any{"hpaManaged": true},
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create hpa target failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/workloads/tgt-hpa-owned/scale", adminTok, map[string]any{"replicas": 10})
	if resp.StatusCode != 409 || !strings.Contains(string(raw), "HPA") {
		t.Fatalf("expected 409 HPA conflict guard on manual scale, got %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/workloads/tgt-hpa-owned/restart", adminTok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"restarting"`) {
		t.Fatalf("expected controlled restart 200, got %d %s", resp.StatusCode, raw)
	}
}

func TestP1Depth_Governance_SQLite(t *testing.T) {
	runP1DepthSuite(t, "sqlite", "")
}

func TestP1Depth_Governance_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_P1_DEPTH_PG_DSN"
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
	runP1DepthSuite(t, "postgres", envKey)
}
