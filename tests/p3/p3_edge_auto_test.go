package p3_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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

func runP3EdgeAutoSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p3-test",
		Roles:      []string{"api", "scheduler", "worker"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    storageCfg,
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog", "materials", "templates", "approvals", "releases", "edgeauto"}},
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

	// 1. RUN-13 & PLT-11: Edge offline reconnect skips expired rollout, blocks arch mismatch, defers busy reboot
	resp, raw := doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/nodes", tok, map[string]any{
		"id": "jetson-sh-01", "region": "cn-east", "site": "store-01", "deviceGroup": "retail-ai", "arch": "arm64", "online": false, "busyWindow": true,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("upsert edge node failed: %d %s", resp.StatusCode, raw)
	}
	// Expired rollout (must be skipped, never replayed!)
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/rollouts", tok, map[string]any{
		"targetGroup": "retail-ai", "version": "v1.0-expired", "arch": "arm64", "expiresAt": time.Now().UTC().Add(-1 * time.Hour),
	})
	// Wrong arch rollout (amd64 on arm64 node)
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/rollouts", tok, map[string]any{
		"targetGroup": "retail-ai", "version": "v2.0-amd64", "arch": "amd64", "expiresAt": time.Now().UTC().Add(1 * time.Hour),
	})
	// Force-reboot rollout during busy window (must be deferred!)
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/rollouts", tok, map[string]any{
		"targetGroup": "retail-ai", "version": "v2.1-reboot", "arch": "arm64", "forceReboot": true, "expiresAt": time.Now().UTC().Add(1 * time.Hour),
	})
	// Valid non-disruptive rollout
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/rollouts", tok, map[string]any{
		"targetGroup": "retail-ai", "version": "v2.2-hotfix", "arch": "arm64", "forceReboot": false, "expiresAt": time.Now().UTC().Add(1 * time.Hour),
	})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/edge/nodes/jetson-sh-01/reconcile", tok, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("edge reconcile failed: %d %s", resp.StatusCode, raw)
	}
	var dec ports.EdgeSyncDecision
	_ = json.Unmarshal(raw, &dec)
	if len(dec.SkippedExpired) != 1 || len(dec.ArchMismatch) != 1 || len(dec.DeferredBusy) != 1 || len(dec.AppliedVersions) != 1 || dec.AppliedVersions[0] != "v2.2-hotfix" {
		t.Fatalf("unexpected edge sync decision: %+v", dec)
	}

	// 2. PLT-10: Auto-remediation circuit breaker stops auto-actions after maxRetries and escalates to human
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/remediations", tok, map[string]any{
		"id": "rem-oom", "alertFingerprint": "oom-order-api", "runbookId": "rb-restart", "cooldownSec": 0, "maxRetries": 2,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create remediation rule failed: %d %s", resp.StatusCode, raw)
	}
	for i := 1; i <= 2; i++ {
		resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/remediations/rem-oom/trigger", tok, nil)
		if resp.StatusCode != 200 || !strings.Contains(string(raw), `"executed":true`) {
			t.Fatalf("expected remediation trigger #%d executed, got %d %s", i, resp.StatusCode, raw)
		}
	}
	// 3rd trigger MUST trip circuit breaker & escalate to human!
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/remediations/rem-oom/trigger", tok, nil)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"circuitOpen":true`) || !strings.Contains(string(raw), `"escalatedHuman":true`) {
		t.Fatalf("expected circuitOpen+escalatedHuman on 3rd trigger, got %d %s", resp.StatusCode, raw)
	}

	// 3. CLD-08: IaC plan requires approval digest match & destroy requires backupVerified=true
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans", tok, map[string]any{
		"id": "iac-destroy-nobak", "provider": "terraform", "planDigest": "sha256:aaa111", "destroyCount": 1, "backupVerified": false,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create iac plan failed: %d %s", resp.StatusCode, raw)
	}
	// Approve with exact digest
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans/iac-destroy-nobak/approve", tok, map[string]any{"expectedDigest": "sha256:aaa111"})
	if resp.StatusCode != 200 {
		t.Fatalf("approve iac plan failed: %d %s", resp.StatusCode, raw)
	}
	// Apply with unverified backup MUST block (409)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans/iac-destroy-nobak/apply", tok, map[string]any{"currentDigest": "sha256:aaa111"})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 for IaC destroy without backupVerified, got %d", resp.StatusCode)
	}
	// Plan drift after approval MUST block (409)
	resp, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans/iac-destroy-nobak/apply", tok, map[string]any{"currentDigest": "sha256:drifted"})
	if resp.StatusCode != 409 {
		t.Fatalf("expected 409 for drifted IaC plan digest, got %d", resp.StatusCode)
	}
	// Valid backupVerified plan approves & applies cleanly
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans", tok, map[string]any{
		"id": "iac-ok", "provider": "opentofu", "planDigest": "sha256:bbb222", "destroyCount": 1, "backupVerified": true,
	})
	doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans/iac-ok/approve", tok, map[string]any{"expectedDigest": "sha256:bbb222"})
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/iac/plans/iac-ok/apply", tok, map[string]any{"currentDigest": "sha256:bbb222"})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"status":"applied"`) {
		t.Fatalf("expected applied IaC plan, got %d %s", resp.StatusCode, raw)
	}

	// 4. CLD-09: Cross-region DR drill recording
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/dr-drills", tok, map[string]any{
		"sourceRegion": "cn-east", "targetRegion": "cn-west", "rpoSeconds": 30, "rtoSeconds": 120, "replicationLagSec": 4, "consistencyOk": true,
	})
	if resp.StatusCode != 201 || !strings.Contains(string(raw), `"status":"passed"`) {
		t.Fatalf("dr drill failed: %d %s", resp.StatusCode, raw)
	}

	// 5. GW-09: Multi-gateway migration blocks silent auth policy drop
	resp, raw = doJSON(t, http.MethodPost, ts.URL+"/api/v1/p3/gateway/migration-check", tok, map[string]any{
		"sourceGateway": "nginx", "targetGateway": "kubernetes-gateway-api",
		"policies": []string{"nginx.ingress.kubernetes.io/auth-url", "rate-limit-100rps"},
	})
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"compatible":false`) || !strings.Contains(string(raw), "auth-url") {
		t.Fatalf("expected incompatible auth-url warning, got %d %s", resp.StatusCode, raw)
	}
}

func TestP3_EdgeAuto_SQLite(t *testing.T) {
	runP3EdgeAutoSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestP3_EdgeAuto_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	envKey := "OPSDOCK_P3_PG_DSN"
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
	runP3EdgeAutoSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:" + envKey})
}

func TestP3_DisabledPlugins_ZeroInstantiation(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfg := kernel.Config{
		Profile:    "local",
		InstanceID: "opsdock-p3-disabled",
		Roles:      []string{"api"},
		HTTP:       kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:    kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:   kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:    kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sandbox")},
		Plugins:    kernel.PluginsConfig{Enabled: []string{"catalog"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Stop(ctx) })
	for _, st := range app.Plugins.Statuses(ctx) {
		if (st.ID == "edgeauto" || st.ID == "opsgov" || st.ID == "ecosystem") && st.FactoryCalls != 0 {
			t.Fatalf("disabled plugin %s instantiated: factoryCalls=%d", st.ID, st.FactoryCalls)
		}
	}
}
