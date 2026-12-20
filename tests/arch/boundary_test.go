package arch_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func collectImports(t *testing.T, dir string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	fset := token.NewFileSet()
	if _, err := os.Stat(dir); err != nil {
		return out
	}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			out[path] = append(out[path], p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestARC02_ARC22_KernelDependencyBoundaries enforces A1/A5/A6 dependency direction rules.
func TestARC02_ARC22_KernelDependencyBoundaries(t *testing.T) {
	root := repoRoot(t)

	kernelForbidden := []string{
		"example.com/opsdock/internal/modules",
		"example.com/opsdock/internal/adapters",
		"example.com/opsdock/internal/platform",
		"example.com/opsdock/internal/bootstrap",
		"example.com/opsdock/plugins",
		"database/sql",
		"github.com/go-chi",
		"modernc.org/sqlite",
		"github.com/jackc/pgx",
		"k8s.io/",
		"github.com/casbin",
	}

	for file, imports := range collectImports(t, filepath.Join(root, "internal/kernel")) {
		for _, imp := range imports {
			for _, bad := range kernelForbidden {
				if strings.HasPrefix(imp, bad) {
					t.Errorf("ARC-02/ARC-22 violation: %s imports forbidden package %s", file, imp)
				}
			}
		}
	}

	modulesForbidden := []string{
		"example.com/opsdock/internal/adapters",
		"example.com/opsdock/plugins",
		"database/sql",
		"github.com/go-chi",
		"modernc.org/sqlite",
		"github.com/jackc/pgx",
		"k8s.io/",
	}
	for file, imports := range collectImports(t, filepath.Join(root, "internal/modules")) {
		for _, imp := range imports {
			for _, bad := range modulesForbidden {
				if strings.HasPrefix(imp, bad) {
					t.Errorf("ARC-02/ARC-22 violation: %s imports forbidden package %s", file, imp)
				}
			}
		}
	}

	// Ensure business modules do not branch on local/server profile strings
	err := filepath.WalkDir(filepath.Join(root, "internal/modules"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(b)
		if strings.Contains(src, `.Profile == "local"`) || strings.Contains(src, `.Profile == "server"`) {
			t.Errorf("ARC-02 violation: %s branches directly on Config.Profile", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Ensure k8s.io/client-go is only imported inside plugins/deploy/kubernetes
	for file, imports := range collectImports(t, root) {
		rel, _ := filepath.Rel(root, file)
		if strings.HasPrefix(rel, "plugins/deploy/kubernetes") {
			continue
		}
		for _, imp := range imports {
			if strings.HasPrefix(imp, "k8s.io/") {
				t.Errorf("ARC-22 violation: %s imports k8s.io outside plugins/deploy/kubernetes", rel)
			}
		}
	}

	// Ensure plugins have zero init() side effects
	err = filepath.WalkDir(filepath.Join(root, "plugins"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "func init(") {
			t.Errorf("ARC-04/ARC-22 violation: plugin %s contains func init()", path)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
