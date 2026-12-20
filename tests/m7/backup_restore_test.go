package m7_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/bootstrap"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/ports"
	"example.com/opsdock/tests/pgharness"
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

// TestARC19_Postgres16BackupRestoreRecoveryMode verifies real pg_dump / psql restore + recovery_mode on PostgreSQL 16.
func TestARC19_Postgres16BackupRestoreRecoveryMode(t *testing.T) {
	ctx := context.Background()
	pg1 := pgharness.StartPG16(t)
	pg2 := pgharness.StartPG16(t)
	backupSQL := filepath.Join(t.TempDir(), "opsdock-pg16.sql")

	st1, err := postgres.Open(ctx, pg1.DSN)
	if err != nil {
		t.Fatal(err)
	}
	if err := st1.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	_ = st1.EnsureWorkspace(ctx, ports.Workspace{ID: "team", Name: "Team"})
	_ = st1.CreateService(ctx, ports.Service{ID: "order-pg", WorkspaceID: "team", ProjectID: "p1", Name: "order-pg", Owner: "alice"})
	_ = st1.EnqueueJob(ctx, ports.Job{
		ID: "job-pg-inflight", WorkspaceID: "team", Kind: "release.execute",
		PluginID: "deploy.sandbox", ResourceKey: "svc:order-pg", OperationID: "op-pg-1", PayloadJSON: "{}",
	})
	_, ok, err := st1.ClaimNextJob(ctx, "pg-node-1", []string{"deploy.sandbox"}, "", 30*time.Second)
	if err != nil || !ok {
		t.Fatalf("pg claim failed: %v %v", ok, err)
	}
	_ = st1.Close()

	t.Setenv("OPSDOCK_PG_SRC", pg1.DSN)
	t.Setenv("OPSDOCK_PG_DST", pg2.DSN)
	cfg1 := kernel.Config{SchemaVersion: 1, Profile: "server-test", Roles: []string{"api"}, Storage: kernel.StorageConfig{Driver: "postgres", DSNRef: "env:OPSDOCK_PG_SRC"}, Jobs: kernel.JobsConfig{Concurrency: 1}}
	cfg2 := kernel.Config{SchemaVersion: 1, Profile: "server-test", Roles: []string{"api"}, Storage: kernel.StorageConfig{Driver: "postgres", DSNRef: "env:OPSDOCK_PG_DST"}, Jobs: kernel.JobsConfig{Concurrency: 1}}

	if err := bootstrap.RunBackup(ctx, cfg1, backupSQL); err != nil {
		t.Fatalf("PG16 backup failed: %v", err)
	}
	if err := bootstrap.RunRestore(ctx, cfg2, backupSQL); err != nil {
		t.Fatalf("PG16 restore failed: %v", err)
	}

	st2, err := postgres.Open(ctx, pg2.DSN)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	if rec, _ := st2.IsRecoveryMode(ctx); !rec {
		t.Fatalf("expected PG16 recovery_mode=true after restore")
	}
	if _, claimed, _ := st2.ClaimNextJob(ctx, "pg-node-2", []string{"deploy.sandbox"}, "", 10*time.Second); claimed {
		t.Fatalf("PG16 restore must block dispatch while in recovery_mode")
	}
	if svc, err := st2.GetService(ctx, "team", "order-pg"); err != nil || svc.ID != "order-pg" {
		t.Fatalf("expected restored PG16 service readable, got %v", err)
	}
}
