//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"fmt"
	"os/exec"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/secrets"
)

func init() {
	BackupHandlers["postgres"] = func(ctx context.Context, cfg kernel.Config, outPath string) error {
		dsn, err := secrets.NewStore().Resolve(ctx, cfg.Storage.DSNRef)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "/opt/homebrew/opt/postgresql@16/bin/pg_dump", "--clean", "--if-exists", "-f", outPath, dsn)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("pg_dump failed: %w: %s", err, string(out))
		}
		return nil
	}
	RestoreHandlers["postgres"] = func(ctx context.Context, cfg kernel.Config, inPath string) error {
		dsn, err := secrets.NewStore().Resolve(ctx, cfg.Storage.DSNRef)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "/opt/homebrew/opt/postgresql@16/bin/psql", dsn, "-f", inPath)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("psql restore failed: %w: %s", err, string(out))
		}
		// Immediately enable recovery_mode so dispatch pauses until in-flight jobs are audited (ARC-19).
		st, err := postgres.Open(ctx, dsn)
		if err != nil {
			return err
		}
		defer st.Close()
		return st.SetRecoveryMode(ctx, true)
	}
}
