package m7_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
)

// TestARC19_BackupRestoreEntersRecoveryModeAndPreventsDoubleDispatch verifies PLT-02 & ARC-19.
func TestARC19_BackupRestoreEntersRecoveryModeAndPreventsDoubleDispatch(t *testing.T) {
	ctx := context.Background()
	srcDir := t.TempDir()
	dstDir := t.TempDir()
	backupFile := filepath.Join(t.TempDir(), "opsdock-backup.db")

	srcCfg := kernel.Config{
		SchemaVersion: 1, Profile: "local", Roles: []string{"api", "worker"},
		Storage: kernel.StorageConfig{Driver: "sqlite", DataDir: srcDir},
		Jobs:    kernel.JobsConfig{Concurrency: 1},
	}
	st, err := sqlite.Open(srcDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_ = st.EnsureWorkspace(ctx, ports.Workspace{ID: "personal", Name: "Personal"})
	_ = st.CreateService(ctx, ports.Service{ID: "order-api", WorkspaceID: "personal", ProjectID: "p1", Name: "order-api", Owner: "alice"})
	// Enqueue & lease an in-flight job BEFORE backup
	_ = st.EnqueueJob(ctx, ports.Job{
		ID: "job-inflight-1", WorkspaceID: "personal", Kind: "release.execute",
		PluginID: "deploy.sandbox", ResourceKey: "svc:order", OperationID: "op-1", PayloadJSON: "{}",
	})
	_, ok, err := st.ClaimNextJob(ctx, "node-old", []string{"deploy.sandbox"}, "", 10*time.Second)
	if err != nil || !ok {
		t.Fatalf("claim failed: %v %v", ok, err)
	}
	_ = st.Close()

	// Run online backup
	if err := bootstrap.RunBackup(ctx, srcCfg, backupFile); err != nil {
		t.Fatalf("backup failed: %v", err)
	}

	// Restore into clean target dir -> MUST activate recovery mode!
	dstCfg := srcCfg
	dstCfg.Storage.DataDir = dstDir
	if err := bootstrap.RunRestore(ctx, dstCfg, backupFile); err != nil {
		t.Fatalf("restore failed: %v", err)
	}

	rst, err := sqlite.Open(dstDir)
	if err != nil {
		t.Fatal(err)
	}
	defer rst.Close()

	rec, err := rst.IsRecoveryMode(ctx)
	if err != nil || !rec {
		t.Fatalf("ARC-19 violation: expected recovery_mode=true after restore, got %v err=%v", rec, err)
	}
	// While in recovery mode, NO jobs may be claimed/dispatched
	if _, claimed, _ := rst.ClaimNextJob(ctx, "node-new", []string{"deploy.sandbox"}, "", 10*time.Second); claimed {
		t.Fatalf("ARC-19 violation: job was dispatched while in recovery mode!")
	}
	// Existing service catalog stays readable while in recovery mode
	svc, err := rst.GetService(ctx, "personal", "order-api")
	if err != nil || svc.ID != "order-api" {
		t.Fatalf("existing service catalog must stay readable after restore: %v", err)
	}
	// Audit in-flight jobs before lifting recovery mode
	leased, _ := rst.ListJobsByStatus(ctx, []string{"leased"})
	if len(leased) != 1 || leased[0].ID != "job-inflight-1" {
		t.Fatalf("expected 1 in-flight leased job to audit, got %+v", leased)
	}
	_ = rst.SetRecoveryMode(ctx, false)
	if recAfter, _ := rst.IsRecoveryMode(ctx); recAfter {
		t.Fatalf("expected recovery_mode=false after audit")
	}
}
