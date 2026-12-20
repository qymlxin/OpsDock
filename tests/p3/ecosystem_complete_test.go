package p3_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/tests/pgharness"
)

func runEcosystemSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-eco-test",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    storageCfg,
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog", "materials", "templates", "approvals", "releases", "ecosystem"}},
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

	// 1. OBS-08: Incident & Postmortem
	resp, raw := doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/incidents", tok, map[string]any{
		"serviceId": "order-api", "severity": "sev2", "commander": "alice", "onCall": "bob",
		"linkedReleaseId": "rel-101", "summary": "DB pool spike", "actionItems": []string{"raise pool cap"},
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), "DB pool spike") {
		t.Fatalf("incident failed: %d %s", resp.StatusCode, raw)
	}

	// 2. OBS-09: SLO exhausted budget restricts releases on normal traffic, NOT on no_traffic
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/slos", tok, map[string]any{
		"serviceId": "order-api", "targetAvailability": 99.9, "budgetRemainingPct": 0.0, "trafficState": "normal",
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"releaseRestricted":true`) {
		t.Fatalf("expected releaseRestricted=true when SLO budget exhausted: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/slos", tok, map[string]any{
		"id": "slo-quiet", "serviceId": "quiet-svc", "targetAvailability": 99.9, "budgetRemainingPct": 0.0, "trafficState": "no_traffic",
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"releaseRestricted":false`) {
		t.Fatalf("expected no_traffic not restricted: %d %s", resp.StatusCode, raw)
	}

	// 3. OBS-07: Trace correlation masks sensitive Authorization/Token headers
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/traces/correlate", tok, map[string]any{
		"traceId": "tr-9f2a", "serviceId": "order-api", "serviceVersion": "v2.1.0", "errorSummary": "502 upstream",
		"headers": map[string]string{"Authorization": "Bearer secret123", "X-Request-ID": "req-1"},
	})
	if resp.StatusCode != 200 || strings.Contains(string(raw), "secret123") || !strings.Contains(string(raw), "***REDACTED***") {
		t.Fatalf("trace redaction failed: %d %s", resp.StatusCode, raw)
	}

	// 4. DB-14: Kafka/RabbitMQ replay blocked without offset approval + idempotency ack, succeeds once approved
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/mq/topics", tok, map[string]any{
		"id": "mq-orders-dlq", "broker": "kafka", "topic": "orders.dlq", "consumerGroup": "cg-billing", "lag": 500, "dlqCount": 120,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create mq topic failed: %d %s", resp.StatusCode, raw)
	}
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/mq/topics/mq-orders-dlq/replay", tok, map[string]any{
		"offsetApproved": false, "idempotencyAck": true,
	})
	if resp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 Precondition Required for MQ replay without offsetApproved, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/mq/topics/mq-orders-dlq/replay", tok, map[string]any{
		"offsetApproved": true, "idempotencyAck": true,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"replayed"`) {
		t.Fatalf("approved MQ replay failed: %d %s", resp.StatusCode, raw)
	}

	// 5. DB-10/11/13: DB restore drill, multi-dialect matrix & tenant RLS check
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/db/restore-drills", tok, map[string]any{
		"dataSourceId": "ds-prod", "backupSuccess": true, "isolatedRestoreOk": true, "recoverySeconds": 42,
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"isolatedRestoreOk":true`) {
		t.Fatalf("db restore drill failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/ecosystem/db/dialects", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "clickhouse") || !strings.Contains(string(raw), "mongodb") {
		t.Fatalf("dialect matrix failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/db/rls-check", tok, map[string]any{
		"dataSourceId": "ds-prod", "sessionTenant": "tenant_a", "requestedTenant": "tenant_b", "connectionReused": false,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"allowed":false`) {
		t.Fatalf("expected cross-tenant RLS denied: %d %s", resp.StatusCode, raw)
	}

	// 6. TPL-08: Nacos/Apollo external config drift blocks silent overwrite (409), confirmOverwrite=true succeeds
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/external-configs", tok, map[string]any{
		"provider": "nacos", "configKey": "order-api.yaml", "expectedDigest": "sha256:111", "actualDigest": "sha256:222", "confirmOverwrite": false,
	})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 for Nacos drift overwrite without confirm, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/external-configs", tok, map[string]any{
		"provider": "nacos", "configKey": "order-api.yaml", "expectedDigest": "sha256:111", "actualDigest": "sha256:222", "confirmOverwrite": true,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"confirmed_sync"`) {
		t.Fatalf("confirmed external config sync failed: %d %s", resp.StatusCode, raw)
	}

	// 7. RUN-10/11: CRD ownership block & GitOps waiting_workload when git merged but pod not ready
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/k8s/crd-check", tok, map[string]any{
		"crdName": "orders.opsdock.io", "controllerHealthy": true, "mutatesClusterCrd": true,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"allowed":false`) {
		t.Fatalf("expected cluster CRD mutation blocked: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/gitops", tok, map[string]any{
		"tool": "argocd", "application": "order-prod", "gitMerged": true, "workloadReady": false,
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"releaseStatus":"waiting_workload"`) {
		t.Fatalf("expected waiting_workload when git merged but workload not ready: %d %s", resp.StatusCode, raw)
	}

	// 8. GW-04/05: Kong unauthorized delete block & non-idempotent POST retry warning
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/gateway/adapter-diff", tok, map[string]any{
		"adapter": "kong", "instance": "prod-kong", "proposedDeletes": []string{"route-admin"}, "allowedScope": []string{"route-order"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"blocked":true`) {
		t.Fatalf("expected unauthorized Kong delete blocked: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/gateway/traffic-policy", tok, map[string]any{
		"method": "POST", "path": "/payments", "retries": 3, "rateLimitRps": 100, "timeoutMs": 2000,
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"nonIdempotent":true`) || !strings.Contains(string(raw), "Idempotency-Key") {
		t.Fatalf("expected non-idempotent retry warning: %d %s", resp.StatusCode, raw)
	}

	// 9. OPS-09, CI-09, IAM-08, IAM-12
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/os-patches", tok, map[string]any{
		"batchName": "batch-1", "baselineVersion": "ubuntu-24.04.2", "targetNodes": []string{"n1", "n2"}, "failedNodes": []string{"n2"}, "incompleteNodes": []string{"n2"},
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"status":"paused_on_failure"`) {
		t.Fatalf("expected paused_on_failure on failed OS patch batch: %d %s", resp.StatusCode, raw)
	}

	doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/runner-quotas", tok, map[string]any{"projectId": "proj-a", "maxConcurrent": 1, "activeJobs": 1, "protectedPool": false})
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/runner-quotas", tok, map[string]any{"projectId": "proj-b", "maxConcurrent": 2, "activeJobs": 0, "protectedPool": true})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/runner-quotas/proj-a/admit", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"admitted":false`) {
		t.Fatalf("expected saturated proj-a rejected: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/runner-quotas/proj-b/admit", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"admitted":true`) {
		t.Fatalf("expected protected proj-b still admitted: %d %s", resp.StatusCode, raw)
	}

	// IAM-08: Cannot retire old cred before new verified (409)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/rotations", tok, map[string]any{
		"kind": "tls_cert", "targetId": "gw-prod", "newCredVerified": false, "oldCredRetired": true,
	})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 retiring unverified credential rotation, got %d", resp.StatusCode)
	}

	// IAM-12: Audit export returns SHA-256 archive & records an audit.export event
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/ecosystem/audit/export", tok, map[string]any{"retentionDays": 180})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"archiveSha256":"sha256:`) {
		t.Fatalf("audit export failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, http.MethodGet, ts.URL+"/api/v1/audit-events", tok, nil)
	if !strings.Contains(string(raw), "audit.export") {
		t.Fatalf("expected self-audited audit.export event in audit log: %s", raw)
	}
}

func TestEcosystemComplete_SQLite(t *testing.T) {
	runEcosystemSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestEcosystemComplete_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_ECO_PG_DSN"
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
	runEcosystemSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:" + envKey})
}
