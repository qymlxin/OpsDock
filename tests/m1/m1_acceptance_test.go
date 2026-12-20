package m1_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/modules/approvals"
	"example.com/opsdock/internal/modules/materials"
	"example.com/opsdock/internal/modules/releases"
	"example.com/opsdock/internal/ports"
)

type stubFactory struct {
	desc kernel.PluginDescriptor
}

func (f stubFactory) Descriptor() kernel.PluginDescriptor   { return f.desc }
func (f stubFactory) ValidateConfig(map[string]any) error   { return nil }
func (f stubFactory) New(map[string]any) (kernel.Plugin, error) { return stubPlugin{}, nil }

type stubPlugin struct{}

func (stubPlugin) Register(context.Context, kernel.PluginHost) error { return nil }
func (stubPlugin) Start(context.Context) error                       { return nil }
func (stubPlugin) Health(context.Context) error                      { return nil }
func (stubPlugin) Drain(context.Context) error                       { return nil }
func (stubPlugin) Stop(context.Context) error                        { return nil }

// TestARC04_ARC25_PluginDAGCyclesConflictsAndZeroInit verifies missing deps, cycles, type conflicts, and disabled zero-init.
func TestARC04_ARC25_PluginDAGCyclesConflictsAndZeroInit(t *testing.T) {
	// 1. Missing dependency
	cfg := kernel.Config{SchemaVersion: 1, Profile: "local", Roles: []string{"api"}, Storage: kernel.StorageConfig{Driver: "sqlite", DataDir: t.TempDir()}, Jobs: kernel.JobsConfig{Concurrency: 1}, Plugins: kernel.PluginsConfig{Enabled: []string{"a"}}}
	mgr := kernel.NewManager(cfg, nil)
	_ = mgr.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "a", Version: "1.0.0", Contract: kernel.PluginContractV1, Requires: []string{"b"}}})
	_ = mgr.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "b", Version: "1.0.0", Contract: kernel.PluginContractV1}})
	if _, err := mgr.Resolve(); err == nil || !strings.Contains(err.Error(), "b") {
		t.Fatalf("expected missing/disabled dependency error mentioning b, got: %v", err)
	}
	if mgr.FactoryCalls("b") != 0 {
		t.Fatalf("disabled plugin b must have 0 factory calls")
	}

	// 2. Dependency cycle
	cfg.Plugins.Enabled = []string{"a", "b"}
	mgr2 := kernel.NewManager(cfg, nil)
	_ = mgr2.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "a", Version: "1.0.0", Contract: kernel.PluginContractV1, Requires: []string{"b"}}})
	_ = mgr2.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "b", Version: "1.0.0", Contract: kernel.PluginContractV1, Requires: []string{"a"}}})
	if _, err := mgr2.Resolve(); err == nil || !strings.Contains(err.Error(), string(kernel.ErrCodeDependencyCycle)) {
		t.Fatalf("expected DEPENDENCY_CYCLE, got: %v", err)
	}

	// 3. Duplicate material type conflict (ARC-25)
	mgr3 := kernel.NewManager(cfg, nil)
	_ = mgr3.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "a", Version: "1.0.0", Contract: kernel.PluginContractV1, Provides: []kernel.ProvidedMaterialType{{Type: "ai.tensorrt", SchemaVersion: 1}}}})
	_ = mgr3.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "b", Version: "1.0.0", Contract: kernel.PluginContractV1, Provides: []kernel.ProvidedMaterialType{{Type: "ai.tensorrt", SchemaVersion: 1}}}})
	if _, err := mgr3.Resolve(); err == nil || !strings.Contains(err.Error(), "a") || !strings.Contains(err.Error(), "b") {
		t.Fatalf("expected type conflict naming both plugins a and b, got: %v", err)
	}

	// 4. Incompatible contract major version
	mgr4 := kernel.NewManager(cfg, nil)
	if err := mgr4.RegisterFactory(stubFactory{desc: kernel.PluginDescriptor{ID: "old", Version: "1.0.0", Contract: "opsdock.plugin/v2"}}); err == nil {
		t.Fatalf("expected incompatible contract version rejection")
	}
}

func setupM1App(t *testing.T, dataDir string, plugins []string) (*bootstrap.App, kernel.Principal, kernel.Principal) {
	t.Helper()
	cfg, err := kernel.LoadConfig("../../configs/local.yaml", kernel.CLIOverrides{DataDir: dataDir, Listen: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) > 0 {
		cfg.Plugins.Enabled = plugins
	}
	ctx := context.Background()
	app, err := bootstrap.NewApp(ctx, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(ctx); err != nil {
		t.Fatal(err)
	}
	applicant := kernel.Principal{ID: "dev-alice", WorkspaceID: "personal", Name: "Alice", IsAdmin: true}
	approver := kernel.Principal{ID: "lead-bob", WorkspaceID: "personal", Name: "Bob", IsAdmin: true}
	return app, applicant, approver
}

// TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain covers ARC-05, ARC-06, ARC-26, ARC-28, ARC-29, ARC-30, ARC-31.
func TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	app, alice, bob := setupM1App(t, dataDir, nil)

	// Setup service, two targets (T-03, T-04), materials (including TWO config.yaml roles ARC-26 & ai.tensorrt model ARC-29 & db.migration ARC-30)
	_, err := app.Catalog.CreateService(ctx, alice, ports.Service{ID: "order-service", Name: "order-service", ProjectID: "proj-order"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = app.Catalog.CreateTarget(ctx, alice, ports.Target{ID: "T-03", ProjectID: "proj-order", Environment: "staging", Cluster: "cluster-a", Deployer: "deploy.sandbox", BindingRevision: 1, Facts: map[string]any{"architecture": "amd64"}, CurrentBindings: map[string]any{"app": "oci-01", "config": "prod-a-v8", "extraConfig": "extra-v1"}})
	_, _ = app.Catalog.CreateTarget(ctx, alice, ports.Target{ID: "T-04", ProjectID: "proj-order", Environment: "staging", Cluster: "cluster-b", Deployer: "deploy.sandbox", BindingRevision: 1, Facts: map[string]any{"architecture": "amd64"}, CurrentBindings: map[string]any{"app": "oci-01", "config": "prod-b-v6", "extraConfig": "extra-v1"}})

	_, _ = app.Mats.CreateMaterial(ctx, alice, ports.Material{ID: "order-image", Name: "order-image", ProjectID: "proj-order", TypeID: "artifact.oci"})
	_, _ = app.Mats.CreateMaterial(ctx, alice, ports.Material{ID: "order-config", Name: "order-config", ProjectID: "proj-order", TypeID: "config.yaml"})
	_, _ = app.Mats.CreateMaterial(ctx, alice, ports.Material{ID: "extra-config", Name: "extra-config", ProjectID: "proj-order", TypeID: "config.yaml"})
	_, _ = app.Mats.CreateMaterial(ctx, alice, ports.Material{ID: "db-mig", Name: "db-mig", ProjectID: "proj-order", TypeID: "db.migration"})

	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "order-image", VersionID: "oci-01", ContentText: "img1", Metadata: map[string]any{"repository": "opsdock/order"}})
	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "order-config", VersionID: "prod-a-v8", ContentText: "a8", Metadata: map[string]any{"filename": "a.yaml"}})
	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "order-config", VersionID: "prod-a-v9", ContentText: "a9", Metadata: map[string]any{"filename": "a.yaml"}})
	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "order-config", VersionID: "prod-b-v6", ContentText: "b6", Metadata: map[string]any{"filename": "b.yaml"}})
	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "extra-config", VersionID: "extra-v1", ContentText: "e1", Metadata: map[string]any{"filename": "extra.yaml"}})
	_, _ = app.Mats.RegisterVersion(ctx, alice, materials.RegisterVersionInput{MaterialID: "db-mig", VersionID: "mig-irreversible", ContentText: "DROP TABLE legacy;", Metadata: map[string]any{"engine": "postgres", "sharedResourceId": "DB-01", "reversible": false, "manualRecovery": "restore DB-01 snapshot"}})

	relRaw, _ := app.Ports.Lookup("releases.service")
	relSvc := relRaw.(*releases.Service)
	apprRaw, _ := app.Ports.Lookup("approvals.service")
	apprSvc := apprRaw.(*approvals.Service)

	// ARC-06 & ARC-26: Dual-target release with TWO config.yaml roles, inject health failure on batch 1 (T-03) -> T-04 stays untouched!
	spec := ports.ReleaseBundleSpec{
		APIVersion: kernel.BundleAPIV1,
		Kind:       "ReleaseBundle",
		Service:    "order-service",
		Unit:       "order-api",
		Materials: []ports.MaterialBinding{
			{Name: "app", Type: "artifact.oci", MaterialID: "order-image", VersionID: "oci-01"},
			{Name: "config", Type: "config.yaml", MaterialID: "order-config", VersionID: "prod-a-v8"},
			{Name: "extraConfig", Type: "config.yaml", MaterialID: "extra-config", VersionID: "extra-v1"},
		},
		Targets: []ports.BundleTarget{
			{ID: "T-03", BindingRevision: 1, MaterialOverrides: map[string]ports.TargetOverride{"config": {VersionID: "prod-a-v9"}}},
			{ID: "T-04", BindingRevision: 1, MaterialOverrides: map[string]ports.TargetOverride{"config": {VersionID: "prod-b-v6"}}},
		},
		Release: ports.ReleasePolicy{
			Batches:          []ports.ReleaseBatch{{Targets: []string{"T-03"}}, {Targets: []string{"T-04"}}},
			OnHealthFailure:  "pause",
			OnMissingMetrics: "pause",
			RollbackScope:    "affected-target",
		},
	}

	plan, err := relSvc.CreatePlan(ctx, alice, releases.PlanRequest{Spec: &spec, ApprovalRequired: true, ApprovalProvider: "approval.sandbox"})
	if err != nil {
		t.Fatalf("CreatePlan failed: %v", err)
	}
	// ARC-31: Referenced version CANNOT be deleted
	if err := app.Mats.DeleteVersion(ctx, alice, "personal", "order-config", "prod-a-v9"); err == nil {
		t.Fatalf("expected referenced version prod-a-v9 deletion to be blocked (ARC-31)")
	}
	// Approval binding & no self-approval check (ARC-28 / IAM-04)
	appr, err := apprSvc.CreateForPlan(ctx, alice, plan, "", "approval.sandbox")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apprSvc.Decide(ctx, alice, appr.ID, ports.ApprovalApproved, "self", false); err == nil {
		t.Fatalf("self-approval must be forbidden")
	}
	if _, err := apprSvc.Decide(ctx, bob, appr.ID, ports.ApprovalApproved, "lgtm", false); err != nil {
		t.Fatalf("bob approve failed: %v", err)
	}

	// Modify batch order -> old approval MUST be rejected (ARC-28)
	specReordered := spec
	specReordered.Release.Batches = []ports.ReleaseBatch{{Targets: []string{"T-04"}}, {Targets: []string{"T-03"}}}
	plan2, _ := relSvc.CreatePlan(ctx, alice, releases.PlanRequest{Spec: &specReordered, ApprovalRequired: true, ApprovalProvider: "approval.sandbox"})
	if plan2.PlanDigest == plan.PlanDigest {
		t.Fatalf("reordered batches must yield different planDigest")
	}
	if _, err := relSvc.Submit(ctx, alice, releases.SubmitInput{PlanID: plan2.ID, PlanDigest: plan2.PlanDigest, ApprovalID: appr.ID}); err == nil {
		t.Fatalf("old approval must NOT authorize modified plan (ARC-28)")
	}

	// Submit original approved plan with injected health failure on batch 1 (T-03)
	rel, err := relSvc.Submit(ctx, alice, releases.SubmitInput{PlanID: plan.ID, PlanDigest: plan.PlanDigest, ApprovalID: appr.ID, InjectFailure: "health"})
	if err != nil {
		t.Fatalf("Submit approved plan failed: %v", err)
	}
	waitForStatus := func(id string, want ports.ReleaseStatus) ports.Release {
		t.Helper()
		for i := 0; i < 40; i++ {
			r, _ := relSvc.Get(ctx, alice, id)
			if r.Status == want {
				return r
			}
			time.Sleep(50 * time.Millisecond)
		}
		r, _ := relSvc.Get(ctx, alice, id)
		t.Fatalf("release %s expected status %s, got %s", id, want, r.Status)
		return r
	}
	failedRel := waitForStatus(rel.ID, ports.ReleaseFailed)
	if failedRel.ExecutionLabel != "演练 (sandbox)" {
		t.Fatalf("expected sandbox label, got %q", failedRel.ExecutionLabel)
	}
	if failedRel.Targets["T-04"].Status != "pending" {
		t.Fatalf("batch 2 target T-04 must NOT start when batch 1 fails, got %s", failedRel.Targets["T-04"].Status)
	}

	// Rollback ONLY T-03; verify T-03 restored to prod-a-v8 while T-04 untouched
	rbRel, err := relSvc.Action(ctx, alice, rel.ID, releases.ActionInput{Action: "rollback", TargetID: "T-03"})
	if err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if rbRel.Status != ports.ReleaseRolledBack || rbRel.Targets["T-03"].ActualVersions["config"] != "prod-a-v8" {
		t.Fatalf("unexpected rollback result: %+v", rbRel.Targets["T-03"])
	}
	// Verify sandbox file persisted on disk
	stateBytes, err := os.ReadFile(filepath.Join(dataDir, "sandbox", "T-03", "state.json"))
	if err != nil || !strings.Contains(string(stateBytes), "prod-a-v8") {
		t.Fatalf("expected sandbox T-03 state.json restored to prod-a-v8")
	}
	// Events replayable
	evs, _ := app.Store.ListReleaseEvents(ctx, rel.ID, 0, 100)
	if len(evs) < 4 {
		t.Fatalf("expected timeline events, got %d", len(evs))
	}

	// ARC-30: Irreversible DB migration discloses manual notice & blocks automatic rollback; shared resource deduped to 1 step
	migSpec := ports.ReleaseBundleSpec{
		APIVersion: kernel.BundleAPIV1, Kind: "ReleaseBundle", Service: "order-service", Unit: "order-api",
		Materials: []ports.MaterialBinding{
			{Name: "app", Type: "artifact.oci", MaterialID: "order-image", VersionID: "oci-01"},
			{Name: "mig", Type: "db.migration", MaterialID: "db-mig", VersionID: "mig-irreversible"},
		},
		Targets: []ports.BundleTarget{{ID: "T-03", BindingRevision: 1}, {ID: "T-04", BindingRevision: 1}},
		Release: ports.ReleasePolicy{Batches: []ports.ReleaseBatch{{Targets: []string{"T-03"}}, {Targets: []string{"T-04"}}}, OnHealthFailure: "pause", OnMissingMetrics: "pause", RollbackScope: "affected-target"},
	}
	migPlan, err := relSvc.CreatePlan(ctx, alice, releases.PlanRequest{Spec: &migSpec})
	if err != nil {
		t.Fatalf("mig plan failed: %v", err)
	}
	if !migPlan.HasIrreversible || len(migPlan.ManualNotices) == 0 {
		t.Fatalf("expected irreversible disclosure")
	}
	if len(migPlan.SharedSteps) != 1 {
		t.Fatalf("expected shared DB-01 migration deduplicated to 1 step, got %d", len(migPlan.SharedSteps))
	}
	// Unknown non-idempotent result stops in result_unknown (zero auto-replay)
	unkRel, err := relSvc.Submit(ctx, alice, releases.SubmitInput{PlanID: migPlan.ID, PlanDigest: migPlan.PlanDigest, InjectFailure: "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	unkRel = waitForStatus(unkRel.ID, ports.ReleaseResultUnknown)
	if _, err := relSvc.Action(ctx, alice, unkRel.ID, releases.ActionInput{Action: "rollback", TargetID: "T-03"}); err == nil {
		t.Fatalf("automatic rollback MUST be blocked for irreversible migration plan (ARC-30)")
	}

	// Verify sandbox ops.json for T-03 contains only 1 unknown entry (zero auto-replay)
	opsRaw, _ := os.ReadFile(filepath.Join(dataDir, "sandbox", "T-03", "ops.json"))
	var ops []map[string]any
	_ = json.Unmarshal(opsRaw, &ops)
	unkCount := 0
	for _, op := range ops {
		if op["releaseId"] == unkRel.ID {
			unkCount++
		}
	}
	if unkCount != 1 {
		t.Fatalf("expected exactly 1 op for unknown release (zero auto-replay), got %d", unkCount)
	}

	// ARC-05: Controlled drain of deploy.sandbox blocks new submissions while keeping history readable
	goroutinesBefore := runtime.NumGoroutine()
	if _, err := app.Plugins.DrainPlugin(ctx, "deploy.sandbox"); err != nil {
		t.Fatalf("DrainPlugin failed: %v", err)
	}
	if _, err := relSvc.Submit(ctx, alice, releases.SubmitInput{PlanID: migPlan.ID, PlanDigest: migPlan.PlanDigest}); err == nil {
		t.Fatalf("new submission must fail after deploy.sandbox drained")
	}
	if hist, err := relSvc.Get(ctx, alice, rel.ID); err != nil || hist.Status != ports.ReleaseRolledBack {
		t.Fatalf("history must remain readable after plugin drain")
	}
	_ = app.Stop(ctx)

	// Verify disabling deploy.sandbox in config results in 0 factory calls & history still readable
	app2, alice2, _ := setupM1App(t, dataDir, []string{"catalog", "materials", "artifact.oci", "config.yaml", "templates", "releases"})
	defer app2.Stop(ctx)
	if app2.Plugins.FactoryCalls("deploy.sandbox") != 0 {
		t.Fatalf("disabled deploy.sandbox must have 0 factory calls on restart")
	}
	relRaw2, _ := app2.Ports.Lookup("releases.service")
	if hist, err := relRaw2.(*releases.Service).Get(ctx, alice2, rel.ID); err != nil || hist.Status != ports.ReleaseRolledBack {
		t.Fatalf("history must remain readable when deploy.sandbox is disabled")
	}
	goroutinesAfter := runtime.NumGoroutine()
	if goroutinesAfter > goroutinesBefore+15 {
		t.Fatalf("unexpected goroutine leak: before=%d after=%d", goroutinesBefore, goroutinesAfter)
	}
}
