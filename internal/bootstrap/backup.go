package bootstrap

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"example.com/opsdock/internal/adapters/storage/sqlite"
	"example.com/opsdock/internal/kernel"
)

// BackupHandlers allows storage drivers like Postgres to register backup/restore logic.
var BackupHandlers = map[string]func(ctx context.Context, cfg kernel.Config, outPath string) error{}
var RestoreHandlers = map[string]func(ctx context.Context, cfg kernel.Config, inPath string) error{}

func RunBackup(ctx context.Context, cfg kernel.Config, outPath string) error {
	if cfg.Storage.Driver == "sqlite" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
			return err
		}
		st, err := sqlite.Open(cfg.Storage.DataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		if err := st.Migrate(ctx); err != nil {
			return err
		}
		// SQLite online VACUUM INTO produces a consistent snapshot even under WAL.
		_ = os.Remove(outPath)
		if _, err := st.RawDB().ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s'", outPath)); err != nil {
			return err
		}
		return nil
	}
	if fn, ok := BackupHandlers[cfg.Storage.Driver]; ok {
		return fn(ctx, cfg, outPath)
	}
	return fmt.Errorf("backup not implemented for driver %q", cfg.Storage.Driver)
}

func RunRestore(ctx context.Context, cfg kernel.Config, inPath string) error {
	if cfg.Storage.Driver == "sqlite" {
		if err := os.MkdirAll(cfg.Storage.DataDir, 0o700); err != nil {
			return err
		}
		dst := filepath.Join(cfg.Storage.DataDir, "opsdock.db")
		_ = os.Remove(dst + "-wal")
		_ = os.Remove(dst + "-shm")
		if err := copyFile(inPath, dst); err != nil {
			return err
		}
		// Enable recovery mode immediately after restore so dispatch pauses until in-flight jobs are audited (ARC-19).
		st, err := sqlite.Open(cfg.Storage.DataDir)
		if err != nil {
			return err
		}
		defer st.Close()
		return st.SetRecoveryMode(ctx, true)
	}
	if fn, ok := RestoreHandlers[cfg.Storage.Driver]; ok {
		return fn(ctx, cfg, inPath)
	}
	return fmt.Errorf("restore not implemented for driver %q", cfg.Storage.Driver)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
