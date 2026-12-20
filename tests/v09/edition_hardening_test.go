package v09_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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

func runEditionAndHardeningSuite(t *testing.T, storageCfg kernel.StorageConfig) {
	t.Helper()
	ctx := context.Background()
	tmp := t.TempDir()

	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		Edition:       "enterprise",
		InstanceID:    "opsdock-v09-test",
		Roles:         []string{"api", "scheduler", "worker"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0", RateLimitPerMin: 200},
		Storage:       storageCfg,
		Identity:      kernel.IdentityConfig{Provider: "local-pairing"},
		Sandbox:       kernel.SandboxConfig{StateDir: filepath.Join(tmp, "sb")},
		Plugins: kernel.PluginsConfig{
			Enabled: []string{
				"edition", "catalog", "materials", "templates", "releases", "approvals",
				"artifact.oci", "config.yaml", "deploy.sandbox", "approval.sandbox",
				"database", "datasource.sqlite", "cloudops", "cloud.s3", "ecosystem",
			},
		},
	}

	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Stop(ctx)

	ts := httptest.NewServer(app.HTTP.Handler())
	defer ts.Close()

	// Create admin token & non-admin viewer token
	adminTok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{
		ID: "admin-1", WorkspaceID: "ws-default", IsAdmin: true, Roles: []string{"owner"},
	}, 2*time.Hour)
	if err != nil {
		t.Fatalf("create admin token: %v", err)
	}
	viewerTok, _, err := app.Identity.IssueSession(ctx, kernel.Principal{
		ID: "viewer-1", WorkspaceID: "ws-default", IsAdmin: false, Roles: []string{"viewer"},
	}, 2*time.Hour)
	if err != nil {
		t.Fatalf("create viewer token: %v", err)
	}

	// 1. Verify Security Headers + Default Enterprise capabilities
	resp, raw := doJSON(t, "GET", ts.URL+"/api/v1/capabilities", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET capabilities: %d %s", resp.StatusCode, raw)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" || resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", resp.Header)
	}
	if resp.Header.Get("X-RateLimit-Limit") != "200" {
		t.Fatalf("expected X-RateLimit-Limit=200, got %q", resp.Header.Get("X-RateLimit-Limit"))
	}
	var caps struct {
		Edition  string   `json:"edition"`
		Revision string   `json:"revision"`
		Features []string `json:"features"`
	}
	_ = json.Unmarshal(raw, &caps)
	if caps.Edition != "enterprise" || !slices.Contains(caps.Features, "ecosystem.center") || !slices.Contains(caps.Features, "cloudops.center") {
		t.Fatalf("expected enterprise features, got %+v", caps)
	}

	// 2. Non-admin RBAC enforcement: viewer cannot switch edition (403)
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/active", viewerTok, map[string]any{"edition": "personal"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin edition switch, got %d %s", resp.StatusCode, raw)
	}

	// 3. Switch edition live: Enterprise -> Personal
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/active", adminTok, map[string]any{"edition": "personal", "reason": "downgrade test"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("switch to personal failed: %d %s", resp.StatusCode, raw)
	}

	// Verify /api/v1/capabilities immediately hides ecosystem.center, cloudops.center, db.workbench
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/capabilities", adminTok, nil)
	_ = json.Unmarshal(raw, &caps)
	if caps.Edition != "personal" {
		t.Fatalf("expected personal edition, got %s", caps.Edition)
	}
	if slices.Contains(caps.Features, "ecosystem.center") || slices.Contains(caps.Features, "cloudops.center") || slices.Contains(caps.Features, "db.workbench") {
		t.Fatalf("enterprise/team features leaked into personal edition: %v", caps.Features)
	}

	// Verify server-side route enforcement returns 503 CAPABILITY_DISABLED
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/ecosystem/slos", adminTok, nil)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(raw), "CAPABILITY_DISABLED") {
		t.Fatalf("expected 503 CAPABILITY_DISABLED on /ecosystem/slos in personal edition, got %d %s", resp.StatusCode, raw)
	}

	// 4. Per-feature switch override: force-enable ecosystem.center even under personal edition!
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/features/ecosystem.center/override", adminTok, map[string]any{"state": "enabled", "reason": "custom addon"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("override ecosystem.center failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/ecosystem/slos", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /ecosystem/slos after enabled override, got %d %s", resp.StatusCode, raw)
	}

	// 5. Hot-update Feature Manifest JSON: move cloudops.center down to personal tier!
	resp, raw = doJSON(t, "PUT", ts.URL+"/api/v1/edition/manifest", adminTok, map[string]any{
		"items": []ports.FeatureCatalogItem{
			{
				Key:            "cloudops.center",
				PluginID:       "cloudops",
				Category:       "governance",
				MinEdition:     "personal",
				DefaultEnabled: true,
				TitleZh:        "多云成本自定义",
				TitleEn:        "Custom CloudOps",
			},
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("manifest update failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/cloud/accounts", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /cloud/accounts after manifest hot-update to personal, got %d %s", resp.StatusCode, raw)
	}

	// 6. Verify Pre-GA Production Readiness Scorecard
	resp, raw = doJSON(t, "GET", ts.URL+"/api/v1/system/readiness-report", adminTok, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readiness report failed: %d %s", resp.StatusCode, raw)
	}
	var rep struct {
		Score   int    `json:"score"`
		Status  string `json:"status"`
		Edition string `json:"edition"`
		Checks  []any  `json:"checks"`
	}
	_ = json.Unmarshal(raw, &rep)
	if rep.Score < 90 || rep.Status != "ready" || rep.Edition != "personal" || len(rep.Checks) < 4 {
		t.Fatalf("unexpected readiness report: %+v", rep)
	}
}

func TestV09_EditionAndHardening_SQLite(t *testing.T) {
	runEditionAndHardeningSuite(t, kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()})
}

func TestV09_EditionAndHardening_Postgres16(t *testing.T) {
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
	t.Setenv("OPSDOCK_V09_PG_DSN", pg.DSN)
	runEditionAndHardeningSuite(t, kernel.StorageConfig{Driver: "postgres", DSNRef: "env:OPSDOCK_V09_PG_DSN"})
}

func TestV09_RateLimitAndDisabledEditionPluginZeroFactoryCalls(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	cfg := kernel.Config{
		SchemaVersion: 1,
		Profile:       "local",
		InstanceID:    "opsdock-rl-test",
		Roles:         []string{"api"},
		HTTP:          kernel.HTTPConfig{Listen: "127.0.0.1:0", RateLimitPerMin: 3},
		Storage:       kernel.StorageConfig{Driver: "sqlite", DataDir: tmp},
		Identity:      kernel.IdentityConfig{Provider: "local-pairing"},
		Plugins:       kernel.PluginsConfig{Enabled: []string{"catalog", "materials", "artifact.oci", "config.yaml"}},
	}
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	defer app.Stop(ctx)

	// Disabled edition plugin must have zero factory calls
	if calls := app.Plugins.FactoryCalls("edition"); calls != 0 {
		t.Fatalf("disabled edition plugin had FactoryCalls=%d, want 0", calls)
	}

	ts := httptest.NewServer(app.HTTP.Handler())
	defer ts.Close()
	tok, _, _ := app.Identity.IssueSession(ctx, kernel.Principal{ID: "u1", WorkspaceID: "ws-default", IsAdmin: true}, time.Hour)

	hit429 := false
	for i := 0; i < 6; i++ {
		resp, raw := doJSON(t, "GET", ts.URL+"/api/v1/capabilities", tok, nil)
		if resp.StatusCode == http.StatusTooManyRequests && strings.Contains(string(raw), "RATE_LIMITED") {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatalf("expected 429 RATE_LIMITED when exceeding RateLimitPerMin=3")
	}
}
