# System Architecture & Dependency Boundaries

OpsDock is engineered around a **strict unidirectional micro-kernel** enforced continuously in CI by `tests/arch/boundary_test.go`.

## Layered Dependency Graph

```text
cmd/opsdock (CLI & daemon entrypoint)
  └── internal/bootstrap (Explicit plugin assembly, zero init() in plugins/)
        ├── internal/adapters/httpapi (Chi v5, security headers, rate limit, edition gate)
        ├── internal/adapters/storage/{sqlite,postgres} (Goose v1-v8 + sqlcgen)
        ├── internal/platform/{authz,audit,capabilities,identity,secrets}
        ├── internal/modules/{catalog,materials,templates,approvals,releases,
        │                     ops,database,access,gateway,ci,governance,
        │                     insights,cloudops,opsgov,edgeauto,ecosystem,
        │                     edition,rbacconsole}
        ├── plugins/{materials,deploy,approval,datasource,jobs,ci,cloud,observe}/*
        └── internal/kernel (ZERO business, storage driver, HTTP, or k8s.io imports!)
```

## Non-Negotiable Architecture Redlines (`ARC-02` / `ARC-22`)

1. **Pure Micro-Kernel (`internal/kernel`)**: Zero imports of business modules, `database/sql`, `chi`, `pgx`, `sqlite`, or `k8s.io/`.
2. **Pure Domain Modules (`internal/modules`)**: Zero imports of `database/sql`, `chi`, storage drivers, or `k8s.io/`, and **zero branching on `Config.Profile == "local"/"server"`**. Modules depend only on interfaces defined in `internal/ports`.
3. **Kubernetes Isolation**: `k8s.io/` client imports are strictly isolated inside `plugins/deploy/kubernetes/`.
4. **Zero-Side-Effect Plugins**: `plugins/` forbids `func init()`. Disabled plugins never have `New()` invoked (`FactoryCalls == 0`), open zero sockets, and start zero goroutines.
5. **Minimal Build Trimming (`opsdock_minimal`)**: Optional integrations use `//go:build !opsdock_minimal`, reducing the binary from ~77 MB to **22 MB** (-71%).

## Dual-Storage Isomorphism

Both SQLite (`internal/adapters/storage/sqlite`) and PostgreSQL 16 (`internal/adapters/storage/postgres`) implement identical `internal/ports` interfaces and Goose v1–v8 migrations, verified by the exact same contract tests (`tests/storage`, `tests/p1`, `tests/p2`, `tests/p3`, `tests/v09`, `tests/v10`).
