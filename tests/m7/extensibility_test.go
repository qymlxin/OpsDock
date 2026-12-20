package m7_test

import (
	"context"
	"testing"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
)

// TestARC39_FourPluginExtensionZeroCoreChange verifies enabling, draining, and disabling all 4 sample plugins.
func TestARC39_FourPluginExtensionZeroCoreChange(t *testing.T) {
	ctx := context.Background()

	// 1. Disabled by default: ALL 4 example plugins MUST have 0 factory calls
	cfgOff, err := kernel.LoadConfig("../../configs/local.yaml", kernel.CLIOverrides{DataDir: t.TempDir(), Listen: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	appOff, err := bootstrap.NewApp(ctx, cfgOff, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer appOff.Stop(ctx)
	for _, id := range []string{"example.db", "example.deployer", "example.material", "example.approval"} {
		if appOff.Plugins.FactoryCalls(id) != 0 {
			t.Fatalf("disabled example plugin %s had %d factory calls", id, appOff.Plugins.FactoryCalls(id))
		}
	}

	// 2. Enabled: all 4 register cleanly & drain cleanly without modifying kernel/approvals/releases
	cfgOn := cfgOff
	cfgOn.Storage.DataDir = t.TempDir()
	cfgOn.Plugins.Enabled = append(append([]string(nil), cfgOff.Plugins.Enabled...), "example.db", "example.deployer", "example.material", "example.approval")
	appOn, err := bootstrap.NewApp(ctx, cfgOn, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer appOn.Stop(ctx)
	for _, id := range []string{"example.db", "example.deployer", "example.material", "example.approval"} {
		if !appOn.Plugins.IsEnabledAndActive(id) {
			t.Fatalf("expected example plugin %s to be active", id)
		}
		if _, err := appOn.Plugins.DrainPlugin(ctx, id); err != nil {
			t.Fatalf("drain %s failed: %v", id, err)
		}
		if appOn.Plugins.IsEnabledAndActive(id) {
			t.Fatalf("expected example plugin %s inactive after drain", id)
		}
	}
	if _, active := appOn.Plugins.MaterialTypeOwner("example.bundle"); active {
		t.Fatalf("expected example.bundle material type inactive after drain")
	}
}
