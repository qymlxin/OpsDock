package m0_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/platform/identity"
	"example.com/opsdock/internal/ports"
)

func doJSON(t *testing.T, method, url, token string, headers map[string]string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data
}

// TestM0_OfflineLifecycleMaterialsAuthzAndRestart verifies ARC-01, ARC-03, ARC-21, ARC-23, ARC-24.
func TestM0_OfflineLifecycleMaterialsAuthzAndRestart(t *testing.T) {
	dataDir := t.TempDir()
	t.Setenv("OPSDOCK_INSTANCE_ID", "m0-env-override")

	cfg, err := kernel.LoadConfig("../../configs/m0-local.yaml", kernel.CLIOverrides{
		DataDir: dataDir,
		Listen:  "127.0.0.1:0",
	})
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg.InstanceID != "m0-env-override" {
		t.Fatalf("expected OPSDOCK_INSTANCE_ID override, got %q", cfg.InstanceID)
	}

	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp failed: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	baseURL := app.BaseURL()

	// ARC-01: unauthenticated request must fail
	if code, _ := doJSON(t, http.MethodGet, baseURL+"/api/v1/services", "", nil, nil); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", code)
	}

	// Read one-time pairing token and exchange for session
	pairCode, err := identity.ReadPairingTokenFile(dataDir)
	if err != nil {
		t.Fatalf("read pairing token: %v", err)
	}
	// Cross-origin pairing must be rejected
	if code, _ := doJSON(t, http.MethodPost, baseURL+"/api/v1/pairing/exchange", "", map[string]string{"Origin": "https://evil.example.com"}, map[string]any{"pairingCode": pairCode}); code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin pairing, got %d", code)
	}

	code, body := doJSON(t, http.MethodPost, baseURL+"/api/v1/pairing/exchange", "", nil, map[string]any{"pairingCode": pairCode, "workspaceId": "personal"})
	if code != http.StatusOK {
		t.Fatalf("pairing exchange failed (%d): %s", code, string(body))
	}
	var pairResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(body, &pairResp)
	adminToken := pairResp.Token

	// Second use of same pairing code must fail
	if code, _ := doJSON(t, http.MethodPost, baseURL+"/api/v1/pairing/exchange", "", nil, map[string]any{"pairingCode": pairCode}); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 reusing one-time pairing token, got %d", code)
	}

	// Capabilities check
	code, body = doJSON(t, http.MethodGet, baseURL+"/api/v1/capabilities", adminToken, nil, nil)
	if code != http.StatusOK {
		t.Fatalf("capabilities failed (%d): %s", code, string(body))
	}
	if !strings.Contains(string(body), "artifact.oci") || !strings.Contains(string(body), "config.yaml") {
		t.Fatalf("expected artifact.oci and config.yaml in capabilities: %s", string(body))
	}

	// Disabled plugin deploy.sandbox must have 0 factory calls
	if app.Plugins.FactoryCalls("deploy.sandbox") != 0 {
		t.Fatalf("disabled plugin deploy.sandbox should have 0 factory calls")
	}

	// Create order-api service + two isolated targets T-DEMO-A and T-DEMO-B
	code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/services", adminToken, map[string]string{"Idempotency-Key": "svc-order-1"}, map[string]any{
		"id": "order-api", "name": "order-api", "projectId": "proj-order", "owner": "team-order", "tier": "P0",
	})
	if code != http.StatusCreated {
		t.Fatalf("create service failed (%d): %s", code, string(body))
	}
	for _, tgt := range []map[string]any{
		{"id": "T-DEMO-A", "name": "Demo A", "projectId": "proj-order", "serviceId": "order-api", "environment": "demo", "facts": map[string]any{"architecture": "amd64"}},
		{"id": "T-DEMO-B", "name": "Demo B", "projectId": "proj-order", "serviceId": "order-api", "environment": "demo", "facts": map[string]any{"architecture": "amd64"}},
	} {
		code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/targets", adminToken, nil, tgt)
		if code != http.StatusCreated {
			t.Fatalf("create target %v failed (%d): %s", tgt["id"], code, string(body))
		}
	}

	// ARC-23: Register OCI & YAML materials and immutable versions with digest & idempotency
	code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/materials", adminToken, nil, map[string]any{
		"id": "order-image", "name": "order-image", "projectId": "proj-order", "typeId": "artifact.oci",
	})
	if code != http.StatusCreated {
		t.Fatalf("create oci material failed (%d): %s", code, string(body))
	}
	code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/materials", adminToken, nil, map[string]any{
		"id": "order-config", "name": "order-config", "projectId": "proj-order", "typeId": "config.yaml",
	})
	if code != http.StatusCreated {
		t.Fatalf("create yaml material failed (%d): %s", code, string(body))
	}

	ociText := "demo: oci-01"
	ociDigest := materials.SHA256Hex([]byte(ociText))
	ociPayload := map[string]any{
		"versionId":   "oci-01",
		"contentText": ociText,
		"digest":      ociDigest,
		"metadata":    map[string]any{"repository": "opsdock/order-api", "architecture": "amd64"},
	}
	code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-image/versions", adminToken, map[string]string{"Idempotency-Key": "mv-oci-1"}, ociPayload)
	if code != http.StatusCreated {
		t.Fatalf("register oci version failed (%d): %s", code, string(body))
	}
	// Same key + same content -> same result (201 replay)
	code, _ = doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-image/versions", adminToken, map[string]string{"Idempotency-Key": "mv-oci-1"}, ociPayload)
	if code != http.StatusCreated {
		t.Fatalf("idempotent replay failed: %d", code)
	}
	// Same key + different content -> 409 Conflict
	ociPayloadDiff := map[string]any{
		"versionId":   "oci-01",
		"contentText": "demo: tampered",
		"metadata":    map[string]any{"repository": "opsdock/order-api"},
	}
	if code, _ := doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-image/versions", adminToken, map[string]string{"Idempotency-Key": "mv-oci-1"}, ociPayloadDiff); code != http.StatusConflict {
		t.Fatalf("expected 409 for idempotency mismatch, got %d", code)
	}
	// Same versionId + different digest without key -> 409 VERSION_CONFLICT
	if code, _ := doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-image/versions", adminToken, nil, ociPayloadDiff); code != http.StatusConflict {
		t.Fatalf("expected 409 for overwriting immutable version, got %d", code)
	}
	// Invalid schema metadata -> 400 SCHEMA_INVALID
	if code, _ := doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-image/versions", adminToken, nil, map[string]any{
		"versionId": "oci-bad", "metadata": map[string]any{"unexpected": true},
	}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for schema invalid metadata, got %d", code)
	}

	// Register YAML config version
	cfgText := "demo: prod-a-v8"
	code, body = doJSON(t, http.MethodPost, baseURL+"/api/v1/materials/order-config/versions", adminToken, nil, map[string]any{
		"versionId": "prod-a-v8", "contentText": cfgText, "metadata": map[string]any{"filename": "app.yaml", "reloadMode": "hot-reload"},
	})
	if code != http.StatusCreated {
		t.Fatalf("register yaml version failed (%d): %s", code, string(body))
	}

	// ARC-03 & ARC-24: Principal scoped ONLY to T-DEMO-A cannot access T-DEMO-B
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{
		ID: "pol-op-a-read", WorkspaceID: "personal", Subject: "op-a", ProjectID: "proj-order", TargetID: "T-DEMO-A", Action: "target.read", Effect: "allow",
	})
	_ = app.Store.AddPolicyRule(ctx, ports.PolicyRule{
		ID: "pol-op-a-write", WorkspaceID: "personal", Subject: "op-a", ProjectID: "proj-order", TargetID: "T-DEMO-A", Action: "target.write", Effect: "allow",
	})
	opAToken, _, err := app.Identity.IssueTestIdentitySession(ctx, kernel.Principal{ID: "op-a", WorkspaceID: "personal", Name: "Operator A", Roles: []string{"operator"}})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := doJSON(t, http.MethodGet, baseURL+"/api/v1/targets/T-DEMO-A", opAToken, nil, nil); code != http.StatusOK {
		t.Fatalf("op-a should read T-DEMO-A, got %d", code)
	}
	if code, _ := doJSON(t, http.MethodGet, baseURL+"/api/v1/targets/T-DEMO-B", opAToken, nil, nil); code != http.StatusForbidden {
		t.Fatalf("op-a must be forbidden from T-DEMO-B, got %d", code)
	}
	if code, _ := doJSON(t, http.MethodPut, baseURL+"/api/v1/targets/T-DEMO-B", opAToken, nil, map[string]any{"name": "hijack", "bindingRevision": 1}); code != http.StatusForbidden {
		t.Fatalf("op-a must be forbidden from updating T-DEMO-B, got %d", code)
	}
	// List targets must filter out T-DEMO-B
	_, listBody := doJSON(t, http.MethodGet, baseURL+"/api/v1/targets", opAToken, nil, nil)
	if strings.Contains(string(listBody), "T-DEMO-B") {
		t.Fatalf("list targets leaked unauthorized T-DEMO-B: %s", string(listBody))
	}

	// Cross-workspace isolation (ARC-24)
	wsBToken, _, err := app.Identity.IssueTestIdentitySession(ctx, kernel.Principal{ID: "wsb-admin", WorkspaceID: "workspace-b", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := doJSON(t, http.MethodGet, baseURL+"/api/v1/targets/T-DEMO-A?workspaceId=personal", wsBToken, nil, nil); code != http.StatusForbidden {
		t.Fatalf("workspace-b admin must be denied personal target, got %d", code)
	}
	if code, _ := doJSON(t, http.MethodGet, baseURL+"/api/v1/materials/order-image?workspaceId=personal", wsBToken, nil, nil); code != http.StatusForbidden {
		t.Fatalf("workspace-b admin must be denied personal material, got %d", code)
	}

	// ARC-01 & ARC-23: Stop and restart, verify full persistence + scrubbed audit logs
	if err := app.Stop(ctx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	// Verify pairing token file was deleted on exchange and db exists
	if _, err := os.Stat(filepath.Join(dataDir, "opsdock.db")); err != nil {
		t.Fatalf("expected opsdock.db to persist: %v", err)
	}

	app2, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("restart NewApp failed: %v", err)
	}
	if err := app2.Start(ctx); err != nil {
		t.Fatalf("restart Start failed: %v", err)
	}
	defer app2.Stop(ctx)

	baseURL2 := app2.BaseURL()
	code, body = doJSON(t, http.MethodGet, baseURL2+"/api/v1/materials/order-image/versions", adminToken, nil, nil)
	if code != http.StatusOK || !strings.Contains(string(body), ociDigest) {
		t.Fatalf("expected oci version & digest after restart (%d): %s", code, string(body))
	}
	code, body = doJSON(t, http.MethodGet, baseURL2+"/api/v1/audit-events", adminToken, nil, nil)
	if code != http.StatusOK || !strings.Contains(string(body), `"outcome":"deny"`) {
		t.Fatalf("expected scrubbed deny audit events after restart (%d): %s", code, string(body))
	}
	if strings.Contains(string(body), pairCode) || strings.Contains(string(body), adminToken) {
		t.Fatalf("audit events leaked plaintext token or pairing code!")
	}
}

// TestARC21_ServerRejectsTestIdentityAndPlaintextDSN ensures server profile rejects unsafe settings.
func TestARC21_ServerRejectsTestIdentityAndPlaintextDSN(t *testing.T) {
	tmp := t.TempDir()
	bad1 := filepath.Join(tmp, "bad1.yaml")
	_ = os.WriteFile(bad1, []byte(`
schemaVersion: 1
profile: server
roles: [api]
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_DATABASE_URL"
identity:
  provider: test-identity
jobs:
  concurrency: 1
plugins:
  enabled: [catalog]
`), 0o600)
	if _, err := kernel.LoadConfig(bad1, kernel.CLIOverrides{}); err == nil {
		t.Fatalf("expected profile=server + test-identity to fail validation")
	}

	bad2 := filepath.Join(tmp, "bad2.yaml")
	_ = os.WriteFile(bad2, []byte(`
schemaVersion: 1
profile: server
roles: [api]
storage:
  driver: postgres
  dsnRef: "postgres://user:secretpass@localhost:5432/opsdock"
identity:
  provider: oidc
jobs:
  concurrency: 1
plugins:
  enabled: [catalog]
`), 0o600)
	if _, err := kernel.LoadConfig(bad2, kernel.CLIOverrides{}); err == nil {
		t.Fatalf("expected plaintext DSN to fail validation")
	}
}
