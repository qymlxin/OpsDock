//go:build !opsdock_minimal

package bootstrap

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"example.com/opsdock/internal/adapters/storage/postgres"
	"example.com/opsdock/internal/kernel"
	"example.com/opsdock/internal/platform/secrets"
)

func resolvePGBinary(name string) string {
	candidates := []string{
		filepath.Join("/opt/homebrew/opt/postgresql@16/bin", name),
		filepath.Join("/usr/local/opt/postgresql@16/bin", name),
	}
	if globDirs, err := filepath.Glob("/usr/lib/postgresql/*/bin"); err == nil {
		for _, d := range globDirs {
			candidates = append(candidates, filepath.Join(d, name))
		}
	}
	if dir := os.Getenv("PG_BIN_DIR"); dir != "" {
		candidates = append([]string{filepath.Join(dir, name)}, candidates...)
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func init() {
	BackupHandlers["postgres"] = func(ctx context.Context, cfg kernel.Config, outPath string) error {
		dsn, err := secrets.NewStore().Resolve(ctx, cfg.Storage.DSNRef)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, resolvePGBinary("pg_dump"), "--clean", "--if-exists", "-f", outPath, dsn)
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
		cmd := exec.CommandContext(ctx, resolvePGBinary("psql"), dsn, "-f", inPath)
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
