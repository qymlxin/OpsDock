package v11_test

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

func runEnterpriseIAMSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		Edition:       "enterprise",
		InstanceID:    "opsdock-v11-test",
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
		ID: "owner-1", WorkspaceID: "ws-v11", IsAdmin: true, Roles: []string{"owner"},
	}, 2*time.Hour)
	if err != nil {
		t.Fatalf("issue admin session: %v", err)
	}

	// 1. Action catalog & custom checkbox role
	resp, raw := doJSON(t, "GET", ts.URL+"/api/v1/rbac/action-catalog", adminTok, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "release.submit") {
		t.Fatalf("action catalog: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/roles", adminTok, map[string]any{
		"name":        "staging_sre",
		"description": "Custom checkbox matrix role",
		"actions":     []string{"catalog.read", "release.read", "release.submit"},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upsert custom role: %d %s", resp.StatusCode, raw)
	}

	// 2. Hierarchical Groups: alice -> pay-team -> eng-dept (bind role to eng-dept!)
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/users", adminTok, map[string]any{
		"username": "alice", "email": "alice@corp.io", "displayName": "Alice",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create user: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/groups", adminTok, map[string]any{
		"name": "eng-dept", "description": "Engineering Department",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create parent group: %d %s", resp.StatusCode, raw)
	}
	var engGroup struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &engGroup)

	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/groups", adminTok, map[string]any{
		"name": "pay-team", "parentGroupId": engGroup.ID, "description": "Payments Team",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create child group: %d %s", resp.StatusCode, raw)
	}
	var payGroup struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &payGroup)

	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/groups/"+payGroup.ID+"/members", adminTok, map[string]any{
		"userId": "alice",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add group member: %d %s", resp.StatusCode, raw)
	}

	// Bind group:eng-dept -> staging_sre
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/bindings", adminTok, map[string]any{
		"subject": "group:eng-dept", "roleId": "staging_sre", "targetId": "*", "effect": "allow",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bind parent group: %d %s", resp.StatusCode, raw)
	}

	// 3. ABAC explicit DENY on group:pay-team for environment=prod && isProduction=true
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/abac-rules", adminTok, map[string]any{
		"name": "deny-prod-submit", "subject": "group:pay-team", "effect": "deny",
		"action": "release.submit", "environment": "prod", "isProduction": "true",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create abac rule: %d %s", resp.StatusCode, raw)
	}

	// Simulate staging -> ALLOW via nested group inheritance (eng-dept)
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/check", adminTok, map[string]any{
		"subject": "alice", "targetId": "T-STG-1", "action": "release.submit",
		"attributes": map[string]string{"environment": "staging", "isProduction": "false"},
	})
	var chk struct {
		Allowed        bool     `json:"allowed"`
		Reason         string   `json:"reason"`
		ResolvedGroups []string `json:"resolvedGroups"`
	}
	_ = json.Unmarshal(raw, &chk)
	if !chk.Allowed || len(chk.ResolvedGroups) < 2 {
		t.Fatalf("expected staging ALLOW with >=2 resolved groups, got %+v (raw=%s)", chk, raw)
	}

	// Simulate prod -> DENY via ABAC explicit deny overriding inherited allow
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/rbac/check", adminTok, map[string]any{
		"subject": "alice", "targetId": "T-PROD-1", "action": "release.submit",
		"attributes": map[string]string{"environment": "prod", "isProduction": "true"},
	})
	_ = json.Unmarshal(raw, &chk)
	if chk.Allowed || !strings.Contains(chk.Reason, "abac deny") {
		t.Fatalf("expected ABAC explicit deny on prod, got %+v", chk)
	}

	// 4. Scoped PAT live HTTP authentication, scope enforcement, and immediate revocation
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/tokens", adminTok, map[string]any{
		"name": "ci-readonly", "principalId": "alice", "tokenType": "pat",
		"allowedActions": []string{"catalog.read"}, "targetScope": "*", "ttlHours": 24,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("mint PAT: %d %s", resp.StatusCode, raw)
	}
	var minted struct {
		Token struct {
			ID string `json:"id"`
		} `json:"token"`
		Plaintext string `json:"plaintext"`
	}
	_ = json.Unmarshal(raw, &minted)
	if !strings.HasPrefix(minted.Plaintext, "opd_pat_") {
		t.Fatalf("expected opd_pat_ prefix, got %s", minted.Plaintext)
	}

	// Allowed action via PAT -> 200 OK
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/services", minted.Plaintext, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected PAT GET /services 200, got %d %s", resp.StatusCode, raw)
	}
	// Action outside PAT scope -> 403 FORBIDDEN
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/services", minted.Plaintext, map[string]any{
		"id": "svc-blocked", "projectId": "p1", "name": "blocked",
	})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected PAT POST /services 403, got %d %s", resp.StatusCode, raw)
	}
	// Revoke PAT -> 401 UNAUTHORIZED immediately!
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/tokens/"+minted.Token.ID+"/revoke", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke PAT: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/services", minted.Plaintext, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected revoked PAT to return 401, got %d %s", resp.StatusCode, raw)
	}

	// 5. Directory Sync preview & apply + SQL Field Masking Policy
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/directory-sync/apply", adminTok, map[string]any{
		"provider": "ldap",
		"mappings": []map[string]any{
			{"externalGroup": "cn=auditors,ou=sec", "opsdockGroup": "sec-auditors", "roleName": "auditor", "members": []string{"diana"}},
		},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "sec-auditors") {
		t.Fatalf("directory sync apply: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "POST", ts.URL+"/api/v1/iam/mask-policies", adminTok, map[string]any{
		"roleName": "dba_oncall", "tablePattern": "orders", "columnPattern": "phone", "maskMode": "unmask",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("field mask policy: %d %s", resp.StatusCode, raw)
	}

	// 6. Workspace-scoped edition override & Unified System Settings Self-Check (Casbin cache telemetry!)
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/workspaces/ws-v11", adminTok, map[string]any{
		"edition": "team", "maxTargets": 80, "maxUsers": 40, "reason": "sandbox workspace cap",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("workspace edition override: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/system/settings/check", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("system settings check: %d %s", resp.StatusCode, raw)
	}
	var sysCheck struct {
		Edition    string `json:"edition"`
		DBHealthy  bool   `json:"dbHealthy"`
		AuthzCache struct {
			Hits  uint64 `json:"hits"`
			Epoch uint64 `json:"epoch"`
		} `json:"authzCache"`
	}
	_ = json.Unmarshal(raw, &sysCheck)
	if sysCheck.Edition != "team" || !sysCheck.DBHealthy || sysCheck.AuthzCache.Hits == 0 {
		t.Fatalf("unexpected system settings check: %+v (raw=%s)", sysCheck, raw)
	}
}

func TestV11_EnterpriseIAM_SQLite(t *testing.T) {
	runEnterpriseIAMSuite(t, kernel.StorageConfig{
		Driver:  "sqlite",
		DataDir: filepath.Join(t.TempDir(), "sqlite-v11"),
	})
}

func TestV11_EnterpriseIAM_Postgres(t *testing.T) {
	cl := pgharness.StartPG16(t)
	st, err := postgres.Open(context.Background(), cl.DSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	if err := st.Migrate(context.Background()); err != nil {
		t.Fatalf("migrate pg: %v", err)
	}
	_ = st.Close()
	t.Setenv("OPSDOCK_V11_PG_DSN", cl.DSN)
	runEnterpriseIAMSuite(t, kernel.StorageConfig{
		Driver: "postgres",
		DSNRef: "env:OPSDOCK_V11_PG_DSN",
	})
}
