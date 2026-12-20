package v10_test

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

func runRbacConsoleSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		Edition:       "team",
		InstanceID:    "opsdock-v10-test",
		Roles:         []string{"api"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:       storageCfg,
		Identity:      kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:       kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sb")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{"edition", "catalog", "materials", "artifact.oci", "config.yaml", "rbacconsole"},
		},
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Stop(ctx)

	ts := httptest.NewServer(app.HTTP.Handler())
	defer ts.Close()

	adminTok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{
		ID: "owner-1", WorkspaceID: "ws-default", IsAdmin: true, Roles: []string{"owner"},
	}, 2*time.Hour)
	if err != nil {
		t.Fatalf("issue admin session: %v", err)
	}

	// 1. Builtin 6 roles auto-seeded
	resp, raw := doJSON(t, "GET", ts.URL+"/api/v1/rbac/roles", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list roles: %d %s", resp.StatusCode, raw)
	}
	var rolesOut struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &rolesOut)
	if len(rolesOut.Items) < 6 {
		t.Fatalf("expected >= 6 builtin roles, got %d", len(rolesOut.Items))
	}

	// 2. Bind alice -> release_manager on T-DEMO-A (syncs live Casbin policy_rules!)
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/bindings", adminTok, map[string]any{
		"subject": "alice", "roleId": "release_manager", "targetId": "T-DEMO-A", "effect": "allow",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create binding: %d %s", resp.StatusCode, raw)
	}
	var bindOut struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &bindOut)

	// 3. Simulate permission: alice allowed on T-DEMO-A, denied on T-PROD-A!
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/check", adminTok, map[string]any{
		"subject": "alice", "targetId": "T-DEMO-A", "action": "release.submit",
	})
	var chk struct {
		Allowed bool   `json:"allowed"`
		Reason  string `json:"reason"`
	}
	_ = json.Unmarshal(raw, &chk)
	if !chk.Allowed {
		t.Fatalf("expected alice allowed on T-DEMO-A, got %+v", chk)
	}

	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/check", adminTok, map[string]any{
		"subject": "alice", "targetId": "T-PROD-A", "action": "release.submit",
	})
	_ = json.Unmarshal(raw, &chk)
	if chk.Allowed {
		t.Fatalf("expected alice DENIED on T-PROD-A, got %+v", chk)
	}

	// 4. Revoke binding -> alice immediately denied on T-DEMO-A!
	resp, raw = doJSON(t, "DELETE", ts.URL+"/api/v1/rbac/bindings/"+bindOut.ID, adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete binding: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/check", adminTok, map[string]any{
		"subject": "alice", "targetId": "T-DEMO-A", "action": "release.submit",
	})
	_ = json.Unmarshal(raw, &chk)
	if chk.Allowed {
		t.Fatalf("expected alice denied after binding revoke, got %+v", chk)
	}

	// 5. Controlled Audited Console: open session, run safe command & verify dangerous command blocked!
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/console/sessions", adminTok, map[string]any{
		"targetId": "T-DEMO-A", "reason": "live health check",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create console session: %d %s", resp.StatusCode, raw)
	}
	var sess struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &sess)

	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/console/sessions/"+sess.ID+"/exec", adminTok, map[string]any{
		"command": "status --service order-api",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"executed"`) {
		t.Fatalf("safe exec failed: %d %s", resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/console/sessions/"+sess.ID+"/exec", adminTok, map[string]any{
		"command": "rm -rf /",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"blocked"`) || !strings.Contains(string(raw), "BLOCKED_DANGEROUS_COMMAND") {
		t.Fatalf("dangerous command should be blocked: %d %s", resp.StatusCode, raw)
	}

	// Verify immutable transcript persisted both entries
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/console/sessions/"+sess.ID+"/transcript", adminTok, nil)
	var tr struct {
		Items []any `json:"items"`
	}
	_ = json.Unmarshal(raw, &tr)
	if len(tr.Items) != 2 {
		t.Fatalf("expected 2 transcript entries, got %d (%s)", len(tr.Items), raw)
	}

	// 6. Tier gating: switching to personal edition disables /api/v1/rbac/roles (503 CAPABILITY_DISABLED)
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/active", adminTok, map[string]any{"edition": "personal"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("switch to personal: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/rbac/roles", adminTok, nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(raw), "CAPABILITY_DISABLED") {
		t.Fatalf("expected 503 CAPABILITY_DISABLED on /rbac/roles in personal edition, got %d %s", resp.StatusCode, raw)
	}
}

func TestV10_RbacConsole_SQLite(t *testing.T) {
	runRbacConsoleSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestV10_RbacConsole_Postgres16(t *testing.T) {
	pg := pgharness.StartPG16(t)
	ctx := context.Background()
	st, err := postgres.Open(ctx, pg.DSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	if err := st.Migrate(ctx); err != nil {
		_ = st.Close()
		t.Fatalf("migrate pg: %v", err)
	}
	_ = st.Close()
	t.Setenv("OPSDOCK_V10_PG_DSN", pg.DSN)
	runRbacConsoleSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:OPSDOCK_V10_PG_DSN"})
}

func TestV10_DisabledRbacConsoleZeroFactoryCalls(t *testing.T) {
	ctx := context.Background()
	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		InstanceID:    "opsdock-v10-disabled",
		Roles:         []string{"api"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0"},
		Storage:       kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()},
		Identity:      kernel.IdentityConfig{Provider: "local-pairing"},
		Plugins:       kernel.PluginsConfig{Enabled: []string{"catalog", "materials", "artifact.oci", "config.yaml"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Stop(ctx)
	if calls := app.Plugins.FactoryCalls("rbacconsole"); calls != 0 {
		t.Fatalf("disabled rbacconsole plugin had FactoryCalls=%d, want 0", calls)
	}
}
