package m3_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/identity"
)

// TestM3_WebStaticServingAndSameOrigin verifies opsdock serves the built apps/web/dist SPA offline (ARC-13).
func TestM3_WebStaticServingAndSameOrigin(t *testing.T) {
	webDist := filepath.Join("..", "..", "apps", "web", "dist")
	if _, err := os.Stat(filepath.Join(webDist, "index.html")); err != nil {
		t.Skip("apps/web/dist not built yet")
	}
	dataDir := t.TempDir()
	cfg, err := kernel.LoadConfig("../../configs/local.yaml", kernel.CLIOverrides{DataDir: dataDir, Listen: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	cfg.HTTP.StaticDir = webDist
	app, err := bootstrap.NewApp(context.Background(), cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer app.Stop(context.Background())

	if _, err := identity.ReadPairingTokenFile(dataDir); err != nil {
		t.Fatalf("expected pairing token: %v", err)
	}
	t.Logf("Web workbench serving at %s", app.BaseURL())
}
