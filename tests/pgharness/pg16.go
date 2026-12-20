package pgharness

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func findPGBinDir() string {
	if envDir := os.Getenv("PG_BIN_DIR"); envDir != "" {
		if _, err := os.Stat(filepath.Join(envDir, "initdb")); err == nil {
			return envDir
		}
	}
	candidates := []string{
		"/opt/homebrew/opt/postgresql@16/bin",
		"/usr/local/opt/postgresql@16/bin",
	}
	if globDirs, err := filepath.Glob("/usr/lib/postgresql/*/bin"); err == nil {
		candidates = append(candidates, globDirs...)
	}
	for _, d := range candidates {
		if _, err := os.Stat(filepath.Join(d, "initdb")); err == nil {
			return d
		}
	}
	if p, err := exec.LookPath("initdb"); err == nil {
		return filepath.Dir(p)
	}
	return "/opt/homebrew/opt/postgresql@16/bin"
}

// Cluster wraps an ephemeral isolated PostgreSQL 16 instance for tests.
type Cluster struct {
	DataDir string
	Port    int
	DSN     string
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// StartPG16 initializes and starts a temporary PostgreSQL 16 server and guarantees cleanup.
func StartPG16(t *testing.T) *Cluster {
	t.Helper()
	pgBinDir := findPGBinDir()
	initdb := filepath.Join(pgBinDir, "initdb")
	pgctl := filepath.Join(pgBinDir, "pg_ctl")
	if _, err := os.Stat(initdb); err != nil {
		t.Fatalf("postgresql initdb not found (searched %s and PATH): %v", pgBinDir, err)
	}

	dir := filepath.Join(t.TempDir(), "pgdata")
	port := freePort(t)
	logFile := filepath.Join(t.TempDir(), "pg.log")

	cmdInit := exec.Command(initdb, "-D", dir, "-U", "opsdock", "--auth=trust", "--encoding=UTF8", "--no-locale")
	if out, err := cmdInit.CombinedOutput(); err != nil {
		t.Fatalf("initdb failed: %v\n%s", err, string(out))
	}

	sockDir, err := os.MkdirTemp("/tmp", "opdpg-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	opts := fmt.Sprintf("-p %d -h 127.0.0.1 -k %s", port, sockDir)
	cmdStart := exec.Command(pgctl, "-D", dir, "-l", logFile, "-o", opts, "-w", "start")
	if out, err := cmdStart.CombinedOutput(); err != nil {
		lg, _ := os.ReadFile(logFile)
		t.Fatalf("pg_ctl start failed: %v\n%s\nlog:\n%s", err, string(out), string(lg))
	}

	t.Cleanup(func() {
		_ = exec.Command(pgctl, "-D", dir, "-m", "immediate", "-w", "stop").Run()
		time.Sleep(50 * time.Millisecond)
	})

	dsn := fmt.Sprintf("postgres://opsdock@127.0.0.1:%d/postgres?sslmode=disable", port)
	return &Cluster{DataDir: dir, Port: port, DSN: dsn}
}
