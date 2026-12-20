> **Language**: **English** | [简体中文](README.zh-CN.md)

# OpsDock

**One Core. Endless Possibilities.**  
A unified, plugin-driven operations and release control plane built in Go, React, Tauri 2, and React Native.

OpsDock serves teams deploying, approving, and recovering services across multiple environments and clusters—while running locally on a single laptop with zero external dependencies (SQLite + isolated sandbox deployer).

## Core Architecture Highlights

- **Lightweight Kernel & Strict Dependency Boundaries**: `internal/kernel` has zero dependencies on storage drivers, HTTP frameworks, or business SDKs (continuously enforced by `tests/arch/boundary_test.go`).
- **Local & Server Isomorphism**: One unified Go codebase and one `opsdock` binary power both local single-process SQLite mode (`local`) and multi-replica PostgreSQL 16 deployments (`server`) scaled independently by `--roles api,scheduler,worker`.
- **Zero-Side-Effect Plugins**: Explicit factory registration, DAG dependency validation, cycle detection, and conflict reporting. Disabled plugins have `FactoryCalls == 0`, zero connections, and zero background tasks.
- **Unified Materials & Frozen Release Plans**: `MaterialType` / `MaterialSchema` (JSON Schema 2020-12) / `Material` / immutable `MaterialVersion` / `ReleaseBundle` / deterministic `planDigest`. Passes all 12 official contract vectors (`D01`–`D12`).
- **Bilingual System i18n**: Product UI defaults to Simplified Chinese (`zh-CN`) and switches seamlessly to English (`en-US`); project documentation defaults to English with Simplified Chinese companions.
- **Shared Cross-Client Contract**: `api/openapi.yaml` (OpenAPI 3.1.1) generates `@opsdock/sdk`, shared across Web (`apps/web`), Desktop (`apps/desktop`, Tauri 2 + Go sidecar), and Mobile (`apps/mobile`, React Native / Expo).
- **Optional P1 & P2 Business Modules**: Host inventory & controlled batch jobs (`OPS-01..06`), host deployers (`deploy.docker`, `deploy.systemd`, `deploy.pm2`), database read-only masked SQL workbench & approval-bound SQL tickets (`DB-01..08`), temporary grants & emergency break-glass (`IAM-07/10`), Feishu OA approval (`IAM-11`), gateway canary routing & NGINX preview (`GW-01..03`), built-in lightweight CI, freeze windows, drift detection, authz-filtered global search, P1-Depth governance (`CAT-05` topology impact, `IAM-09` multi-stage countersign, `OBS-05` alert dedup/silences, `PLT-05` platform self-monitoring, `RUN-03` HPA guard), P2-A delivery insights & Redis (`REL-12` DORA retry-dedup metrics, `REL-11` release trains, `CI-08` multi-arch guard, `DB-12` pure-Go RESP2 Redis governance), and P2-B multi-cloud FinOps & platform ops (`CLD-01..07` read-only cost allocation/idle/exposure scanner with zero auto-delete, `CLD-06` pure-Go AWS SigV4 S3/MinIO plugin, `TPL-09` feature flags, `GW-07` SHA-256 API consumers & revocation, `PLT-09` runbooks, `IAM-13` non-mutating policy dry-run).

## Quick Start

### Local Minimal Mode (M0, Zero External Dependencies)

```bash
go build -o bin/opsdock ./cmd/opsdock
./bin/opsdock config check --config configs/m0-local.yaml
./bin/opsdock start --config configs/m0-local.yaml
```

### Local Full Sandbox / P1 Mode

```bash
pnpm --filter @opsdock/web build
./bin/opsdock start --config configs/local.yaml --static-dir ./apps/web/dist --listen 127.0.0.1:8080
# Or enable all P1 business modules:
./bin/opsdock start --config configs/p1-full.yaml --static-dir ./apps/web/dist --listen 127.0.0.1:8080
```

### Multi-Replica Server Mode (PostgreSQL 16)

```bash
export OPSDOCK_DATABASE_URL="postgres://..."
./bin/opsdock migrate --config configs/server.yaml
./bin/opsdock start --config configs/server.yaml --roles api
./bin/opsdock start --config configs/server.yaml --roles scheduler
./bin/opsdock start --config configs/server.yaml --roles worker
```

## Documentation

- [Development Principles & Engineering Standards (incl. UI Prototype-First)](docs/development-principles.md) ([中文](docs/development-principles.zh-CN.md))
- [UI Prototype Archive (Web P0/P1 · Desktop · Mobile)](docs/design/prototypes/README.md) ([中文](docs/design/prototypes/README.zh-CN.md))
- [Implementation Status Matrix (M0–M7 + P1)](docs/implementation-status.md) ([中文](docs/implementation-status.zh-CN.md))
- [Verification & Delivery Report](docs/verification-report.md) ([中文](docs/verification-report.zh-CN.md))
- [ADR-0001: Technology Stack Baseline](docs/decisions/0001-stack.md) ([中文](docs/decisions/0001-stack.zh-CN.md))
- [ADR-0002: UI Prototype-First Gate](docs/decisions/0002-ui-prototype-first.md) ([中文](docs/decisions/0002-ui-prototype-first.zh-CN.md))
- [Local Quickstart Guide](docs/guides/local-quickstart.md) ([中文](docs/guides/local-quickstart.zh-CN.md))
- [Server Deployment, Multi-Replica & Backup/Restore Guide](docs/guides/server-deployment.md) ([中文](docs/guides/server-deployment.zh-CN.md))
- [Plugin Development Guide](docs/guides/plugin-development.md) ([中文](docs/guides/plugin-development.zh-CN.md))
- [Cross-Client Build Guide](docs/guides/client-builds.md) ([中文](docs/guides/client-builds.zh-CN.md))

## Verification & Release Scripts

```bash
./scripts/verify-m0.sh                # M0 offline end-to-end CLI verification
./scripts/benchmark-arc20.sh          # ARC-20 binary size, RSS & multi-replica benchmark
./scripts/check-codegen.sh            # ARC-40 sqlc/SDK zero-drift & full rebuild check
./scripts/release.sh --version v0.3.0 # Multi-platform release packaging & smoke test
```
