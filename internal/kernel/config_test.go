package kernel

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeclarativeEditionConfigExpansion(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "enterprise-server.yaml")
	yamlContent := `schemaVersion: 1
profile: server
edition: enterprise
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_PG_DSN"
identity:
  provider: oidc
plugins:
  extra: ["custom.plugin"]
  disable: ["deploy.pm2"]
`
	if err := os.WriteFile(cfgPath, []byte(yamlContent), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(cfgPath, CLIOverrides{})
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if len(cfg.Roles) != 3 {
		t.Fatalf("expected default 3 roles, got %v", cfg.Roles)
	}
	if cfg.HTTP.Listen != "0.0.0.0:8080" {
		t.Fatalf("expected default server listen 0.0.0.0:8080, got %s", cfg.HTTP.Listen)
	}
	if !cfg.HasPlugin("rbacconsole") || !cfg.HasPlugin("ecosystem") || !cfg.HasPlugin("custom.plugin") {
		t.Fatalf("expected enterprise + extra plugins enabled, got %v", cfg.Plugins.Enabled)
	}
	if cfg.HasPlugin("deploy.pm2") {
		t.Fatalf("expected deploy.pm2 to be disabled via plugins.disable")
	}
	if cfg.HasPlugin("approval.sandbox") {
		t.Fatalf("expected approval.sandbox to be omitted automatically in profile=server")
	}
}

func TestBundledEditionConfigsLoadCleanly(t *testing.T) {
	cases := []struct {
		file    string
		wantMin int
		mustHas string
	}{
		{"../../configs/editions/personal.yaml", 15, "ci.builtin"},
		{"../../configs/editions/team.yaml", 29, "rbacconsole"},
		{"../../configs/editions/enterprise.yaml", 34, "ecosystem"},
	}
	for _, tc := range cases {
		cfg, err := LoadConfig(tc.file, CLIOverrides{})
		if err != nil {
			t.Fatalf("%s failed: %v", tc.file, err)
		}
		if len(cfg.Plugins.Enabled) != tc.wantMin {
			t.Fatalf("%s: want %d plugins, got %d (%v)", tc.file, tc.wantMin, len(cfg.Plugins.Enabled), cfg.Plugins.Enabled)
		}
		if !cfg.HasPlugin(tc.mustHas) {
			t.Fatalf("%s missing plugin %s", tc.file, tc.mustHas)
		}
	}
}
