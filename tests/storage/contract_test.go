package storage_test

import (
	"context"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
)

// TestARC07_ARC32_DualStorageContract executes the identical contract suite against BOTH SQLite and PostgreSQL 16.
func TestARC07_ARC32_DualStorageContract(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		st, err := sqlite.Open(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if err := st.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		runStoreContract(t, st)
	})

	t.Run("postgres16", func(t *testing.T) {
		pg := pgharness.StartPG16(t)
		st, err := postgres.Open(context.Background(), pg.DSN)
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		if err := st.Migrate(context.Background()); err != nil {
			t.Fatal(err)
		}
		runStoreContract(t, st)
	})
}

func runStoreContract(t *testing.T, st ports.Store) {
	ctx := context.Background()

	if err := st.CheckSchemaCompatibility(ctx); err != nil {
		t.Fatalf("schema compat failed: %v", err)
	}

	// Workspaces, services, targets & optimistic revision lock
	if err := st.EnsureWorkspace(ctx, ports.Workspace{ID: "ws1", Name: "WS1"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateService(ctx, ports.Service{ID: "order-api", WorkspaceID: "ws1", ProjectID: "p1", Name: "order-api", Owner: "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateTarget(ctx, ports.Target{ID: "T-03", WorkspaceID: "ws1", ProjectID: "p1", Name: "A", Environment: "staging", BindingRevision: 1, Facts: map[string]any{"architecture": "amd64"}}); err != nil {
		t.Fatal(err)
	}
	tgt, err := st.GetTarget(ctx, "ws1", "T-03")
	if err != nil {
		t.Fatal(err)
	}
	// Stale revision update must conflict
	if err := st.UpdateTarget(ctx, tgt, 999); err == nil {
		t.Fatalf("expected conflict updating target with stale revision")
	}
	tgt.BindingRevision = 2
	if err := st.UpdateTarget(ctx, tgt, 1); err != nil {
		t.Fatalf("valid target update failed: %v", err)
	}

	// Material schema immutability & version ref protection (ARC-32)
	if err := st.UpsertMaterialType(ctx, ports.MaterialType{ID: "artifact.oci", ContractVersion: 1, OwnerPlugin: "artifact.oci", DisplayName: "OCI", Family: "artifact", Actions: []string{"resolve"}, SchemaVersion: 1, Active: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMaterialSchema(ctx, ports.MaterialSchema{TypeID: "artifact.oci", SchemaVersion: 1, SchemaJSON: `{"type":"object"}`, Digest: "sha256:aaa"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMaterialSchema(ctx, ports.MaterialSchema{TypeID: "artifact.oci", SchemaVersion: 1, SchemaJSON: `{"type":"string"}`, Digest: "sha256:bbb"}); err == nil {
		t.Fatalf("expected VERSION_CONFLICT overwriting schema digest")
	}
	if err := st.CreateMaterial(ctx, ports.Material{ID: "img1", WorkspaceID: "ws1", ProjectID: "p1", TypeID: "artifact.oci", Name: "img1", Owner: "alice"}); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMaterialVersion(ctx, ports.MaterialVersion{ID: "v1", WorkspaceID: "ws1", ProjectID: "p1", MaterialID: "img1", TypeID: "artifact.oci", SchemaVersion: 1, Source: "test", ContentRef: "inline:1", Digest: "sha256:111", CreatedBy: "alice"}); err != nil {
		t.Fatal(err)
	}
	// Bundle references v1 -> deletion must fail
	if err := st.CreateBundle(ctx, ports.MaterialBundle{
		ID: "b1", Revision: 1, WorkspaceID: "ws1", ProjectID: "p1", ServiceID: "order-api", UnitID: "api", Digest: "sha256:b1", CreatedBy: "alice",
		Spec: ports.ReleaseBundleSpec{
			APIVersion: kernel.BundleAPIV1, Kind: "ReleaseBundle", Service: "order-api", Unit: "api",
			Materials: []ports.MaterialBinding{{Name: "app", Type: "artifact.oci", MaterialID: "img1", VersionID: "v1"}},
			Targets:   []ports.BundleTarget{{ID: "T-03", BindingRevision: 2}},
			Release:   ports.ReleasePolicy{Batches: []ports.ReleaseBatch{{Targets: []string{"T-03"}}}, OnHealthFailure: "pause", OnMissingMetrics: "pause", RollbackScope: "affected-target"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteMaterialVersion(ctx, "ws1", "img1", "v1"); err == nil {
		t.Fatalf("expected delete of referenced version to fail")
	}

	// Idempotency & external event deduplication
	if err := st.SaveIdempotency(ctx, ports.IdempotencyRecord{WorkspaceID: "ws1", ActorID: "u1", Operation: "op1", Key: "k1", RequestHash: "h1", StatusCode: 201, ResponseBody: `{"ok":true}`}); err != nil {
		t.Fatal(err)
	}
	rec, found, err := st.GetIdempotency(ctx, "ws1", "u1", "op1", "k1")
	if err != nil || !found || rec.RequestHash != "h1" {
		t.Fatalf("idempotency lookup failed: found=%v err=%v", found, err)
	}
	ins1, _ := st.RecordExternalEvent(ctx, ports.ExternalEventRecord{Provider: "dingtalk", Org: "org1", EventID: "evt-1", PayloadHash: "p1"})
	ins2, _ := st.RecordExternalEvent(ctx, ports.ExternalEventRecord{Provider: "dingtalk", Org: "org1", EventID: "evt-1", PayloadHash: "p1"})
	if !ins1 || ins2 {
		t.Fatalf("external event dedup failed: ins1=%v ins2=%v", ins1, ins2)
	}

	// Job lease claim, fencing token rejection, and recovery mode
	if err := st.EnqueueJob(ctx, ports.Job{ID: "j1", WorkspaceID: "ws1", Kind: "release.execute", PluginID: "deploy.sandbox", ResourceKey: "r1", OperationID: "op1", PayloadJSON: "{}"}); err != nil {
		t.Fatal(err)
	}
	// Worker with incompatible plugin MUST NOT claim deploy.sandbox job
	if _, ok, _ := st.ClaimNextJob(ctx, "w-incompat", []string{"deploy.other"}, "", 5*time.Second); ok {
		t.Fatalf("incompatible worker must not claim deploy.sandbox job")
	}
	j, ok, err := st.ClaimNextJob(ctx, "w1", []string{"deploy.sandbox"}, "", 200*time.Millisecond)
	if err != nil || !ok || j.ClaimGeneration != 1 {
		t.Fatalf("claim failed: ok=%v gen=%d err=%v", ok, j.ClaimGeneration, err)
	}
	// Wait for lease expiry, w2 re-claims with generation=2
	time.Sleep(300 * time.Millisecond)
	j2, ok, err := st.ClaimNextJob(ctx, "w2", []string{"deploy.sandbox"}, "", 5*time.Second)
	if err != nil || !ok || j2.ClaimGeneration != 2 {
		t.Fatalf("reclaim failed: ok=%v gen=%d err=%v", ok, j2.ClaimGeneration, err)
	}
	// Stale w1 (generation 1) MUST be rejected!
	if updated, _ := st.CompleteJob(ctx, "j1", "w1", 1, "completed", ""); updated {
		t.Fatalf("stale claim generation 1 MUST be rejected")
	}
	if updated, _ := st.CompleteJob(ctx, "j1", "w2", 2, "completed", ""); !updated {
		t.Fatalf("current claim generation 2 must succeed")
	}

	// Release events strictly monotonic seq
	if err := st.CreateRelease(ctx, ports.Release{ID: "rel1", WorkspaceID: "ws1", ProjectID: "p1", PlanID: "pln1", PlanDigest: "sha256:x", ServiceID: "order-api", UnitID: "api", Status: ports.ReleaseQueued, Version: 1, CreatedBy: "alice"}, nil); err != nil {
		t.Fatal(err)
	}
	e1, err := st.AppendReleaseEvent(ctx, "rel1", "ev.a", "", "{}")
	if err != nil || e1.Seq != 1 {
		t.Fatalf("event 1 seq expected 1, got %+v err=%v", e1, err)
	}
	e2, err := st.AppendReleaseEvent(ctx, "rel1", "ev.b", "", "{}")
	if err != nil || e2.Seq != 2 {
		t.Fatalf("event 2 seq expected 2, got %+v err=%v", e2, err)
	}
	evs, _ := st.ListReleaseEvents(ctx, "rel1", 1, 10)
	if len(evs) != 1 || evs[0].Seq != 2 {
		t.Fatalf("cursor resume afterSeq=1 failed: %+v", evs)
	}

	// Resource mutex lock
	l1, _ := st.AcquireResourceLock(ctx, "svc:order", "w1", 5*time.Second)
	l2, _ := st.AcquireResourceLock(ctx, "svc:order", "w2", 5*time.Second)
	if !l1 || l2 {
		t.Fatalf("resource lock failed: l1=%v l2=%v", l1, l2)
	}
	_ = st.ReleaseResourceLock(ctx, "svc:order", "w1")
	l3, _ := st.AcquireResourceLock(ctx, "svc:order", "w2", 5*time.Second)
	if !l3 {
		t.Fatalf("expected w2 to acquire released lock")
	}

	// Audit record & list
	if err := st.RecordAudit(ctx, ports.AuditEvent{ID: "aud1", WorkspaceID: "ws1", ActorID: "alice", Action: "test", Resource: "res", Outcome: "ok"}); err != nil {
		t.Fatal(err)
	}
	auds, err := st.ListAudit(ctx, ports.AuditFilter{WorkspaceID: "ws1"})
	if err != nil || len(auds) != 1 {
		t.Fatalf("audit list failed: %v len=%d", err, len(auds))
	}

	// Schedule unique constraint
	now := time.Now().UTC().Truncate(time.Second)
	s1, _ := st.CreateSchedule(ctx, ports.ScheduleRecord{ID: "sch1", WorkspaceID: "ws1", PlanID: "pln1", PlanDigest: "sha256:x", Generation: 1, ScheduledAt: now, Timezone: "UTC"})
	s2, _ := st.CreateSchedule(ctx, ports.ScheduleRecord{ID: "sch2", WorkspaceID: "ws1", PlanID: "pln1", PlanDigest: "sha256:x", Generation: 1, ScheduledAt: now, Timezone: "UTC"})
	if !s1 || s2 {
		t.Fatalf("schedule unique constraint failed: s1=%v s2=%v", s1, s2)
	}
}
