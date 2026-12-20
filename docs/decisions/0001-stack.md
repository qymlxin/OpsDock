> **Language**: **English** | [简体中文](0001-stack.zh-CN.md)

# ADR-0001: OpsDock Technology Stack & Dependency Baseline

- **Status**: Accepted (active from M0, incrementally updated)
- **Date**: 2026-12-20
- **Acceptance Mapping**: ARC-21, ARC-22, ARC-40

## 1. Context

OpsDock requires a single engineering baseline capable of running as a zero-dependency local single binary (SQLite), scaling out as multi-replica server processes (PostgreSQL 16), sharing one typed contract across Web / Tauri 2 Desktop / React Native Mobile, and enabling or disabling plugins with zero background side effects.

## 2. Verified Toolchain Baseline

| Tool | Verified Version | Notes |
| --- | --- | --- |
| OS / Arch | macOS (`darwin/arm64`) & Linux (`ubuntu-latest`) | Cross-compiled to `linux`/`darwin`/`windows` |
| Go | `go1.26.0` | `-mod=readonly`, pure-Go SQLite (`CGO_ENABLED=0`) |
| Node.js / pnpm | `v22.22.0` / `10.18.3` | Frozen lockfile workspace |
| Rust / Cargo | `1.97.1` | Tauri 2 desktop host shell |
| SQLite / PostgreSQL | SQLite `3.51.0` / PostgreSQL `16.15` | Dual-storage contract verified |

## 3. Core Dependencies & Isolation Boundaries

| Domain | Dependency | Boundary |
| --- | --- | --- |
| HTTP Router | `github.com/go-chi/chi/v5` | Strictly inside `internal/adapters/httpapi` & `internal/bootstrap` |
| Config | `gopkg.in/yaml.v3` | YAML + `OPSDOCK_` env + CLI overrides |
| SQLite | `modernc.org/sqlite` | Pure-Go (`CGO_ENABLED=0`), isolated in `internal/adapters/storage/sqlite` & `plugins/datasource/sqlite_ds` |
| PostgreSQL | `github.com/jackc/pgx/v5/stdlib` | Isolated in `internal/adapters/storage/postgres` & `plugins/datasource/postgres_ds` |
| Migrations & SQL | `goose/v3` + `sqlc` | Embedded dialect-specific SQL migrations and generated queries |
| Schema & Authz | `jsonschema/v6` (2020-12) + `casbin/v2` | Strict workspace/project/target scope enforcement |
| Kubernetes | `k8s.io/client-go` | Strictly isolated inside `plugins/deploy/kubernetes` |
| Frontend & Clients | React, TypeScript strict, Vite, TanStack Query, Zustand, Zod, `openapi-typescript`, Tauri 2, React Native (Expo 52) | Shared OpenAPI 3.1.1 contract & lazy-loaded heavy panels |

## 4. Explicitly Excluded Startup Dependencies

Redis, NATS, Kafka, Temporal, external message brokers, and out-of-process RPC plugin daemons are excluded from startup dependencies. Leases, fencing tokens, idempotency, transactional outbox, and SSE event streams are backed directly by SQLite (local) or PostgreSQL 16 (server).

## 5. Boundary Enforcement Command

```bash
go test -v -count=1 ./tests/arch/...
```
