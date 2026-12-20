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
- **Optional P1, P2 & P3 Full-Lifecycle Modules**:
  - **P1 Core & Depth**: Host inventory & controlled batch jobs (`OPS-01..06`), host deployers (`deploy.docker`, `deploy.systemd`, `deploy.pm2`), database read-only masked SQL workbench & approval-bound SQL tickets (`DB-01..08`), temporary grants & break-glass (`IAM-07/10`), Feishu/DingTalk OA approval (`IAM-03/11`), gateway canary routing & NGINX preview (`GW-01..03`), built-in lightweight CI, freeze windows, drift detection, global search, topology impact (`CAT-05`), multi-stage countersign (`IAM-09`), alert dedup/silences (`OBS-05`), platform self-monitoring (`PLT-05`), HPA guard (`RUN-03`).
  - **P2 Full Delivery, FinOps & OpsGov (`v0.2.0` – `v0.4.0`)**: DORA retry-dedup metrics (`REL-12`), cross-service release trains (`REL-11`), multi-arch guard (`CI-08`), pure-Go RESP2 Redis governance (`DB-12`), read-only multi-cloud cost allocation & zero-auto-delete idle/exposure scanner (`CLD-01..07`), pure-Go AWS SigV4 S3/MinIO plugin (`CLD-06`), feature flags (`TPL-09`), SHA-256 API consumers & revocation (`GW-07`), runbooks (`PLT-09`), non-mutating IAM policy dry-run (`IAM-13`), service lifecycle active-traffic decommission guard (`CAT-07`), ephemeral PR envs (`CAT-08`), controlled cron jobs & SHA-256 file distribution (`OPS-07/08`), live DB diagnostics & 2-step kill (`DB-09`), API breaking-change detection & 3rd-party API tracking (`GW-06/08`), Helm snapshot diff & K8s node drain PDB guard (`RUN-09/12`).
  - **P3 Edge, Self-Healing & Resilience (`v0.5.0`)**: Edge & offline node rollout with expired-command skip & busy-window reboot defer (`RUN-13`/`PLT-11`), Runbook auto-remediation circuit breaker to human escalation (`PLT-10`), IaC Terraform/OpenTofu plan digest approval & destroy backup gate (`CLD-08`), cross-region DR drills (`CLD-09`), and multi-gateway migration zero-silent-auth-drop guard (`GW-09`).
  - **100% Appendix A Full Ecosystem Completion (`v0.7.0`)**: SLO error-budget release restriction (`OBS-09`), incident postmortems & masked trace samples (`OBS-07/08`), Kafka/RabbitMQ DLQ controlled replay with offset approval (`DB-14`), database restore drills / multi-dialect matrix / multi-tenant RLS isolation (`DB-10/11/13`), Nacos/Apollo external config drift (`TPL-08`), K8s CRD & ArgoCD GitOps sync state (`RUN-10/11`), Caddy/Kong traffic policies & non-idempotent retry warnings (`GW-04/05`), OS patch batches (`OPS-09`), CI runner quota pools (`CI-09`), credential rotation (`IAM-08`), and self-audited SHA-256 audit archive export (`IAM-12`).
- **UX, Onboarding & Command Palette (`v0.8.0`)**: 5-group capability-gated sidebar, `⌘K`/`Ctrl+K` quick-jump command palette, interactive 4-step Workbench onboarding checklist with 1-click Demo Sandbox Seeder, high-contrast `PROD` target warning bar, collapsible capabilities drawer, `<EmptyState />` guidance, mode-tabbed login, and 100% `en-US`/`zh-CN` parity with zero leaked strings.
- **Tiered Editions (`Personal` / `Team` / `Enterprise`), Feature Switchboard & Visual RBAC Console (`v0.9.0` – `v1.0.0` GA)**: Single unified binary with official tier presets (`configs/editions/{personal,team,enterprise}.yaml`), runtime edition switching, per-feature 3-state overrides (`inherit`/`enabled`/`disabled`), hot-updatable JSON feature manifests, defense-in-depth headers & token-bucket rate limiting, production readiness scorecard, live Casbin-synced Visual RBAC Role Matrix, and a Controlled Audited Console with destructive-command guardrails.
- **Production Container, Helm & Full-Platform Desktop Releases (`v1.0.0` GA)**: Multi-arch `Dockerfile` (`linux/amd64` + `linux/arm64` published to GHCR), `deploy/docker-compose.prod.yml`, Kubernetes Helm Chart (`deploy/helm/opsdock/`), and GitHub Releases shipping Go/Web packages + **macOS (`.app`), Linux (`.deb`), and Windows (`NSIS .exe`)** Tauri 2 desktop installers.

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

## Official Website & Online Documentation Portal

OpsDock includes an enterprise-grade bilingual (**English** & **Simplified Chinese**) official website and VitePress documentation portal (`apps/docs/`) covering User Guides, Editions, Production Operations, Architecture, Plugin SDK, and OpenAPI/SDK reference:

```bash
pnpm docs:dev     # Launch interactive local official website & docs portal
pnpm docs:build   # Build static production portal (auto-deployed via .github/workflows/docs.yml)
```

## Documentation

- [Development Principles & Engineering Standards (incl. SemVer 2.0.0 & UI Prototype-First)](docs/development-principles.md) ([中文](docs/development-principles.zh-CN.md))
- [Versioning Policy & Product Roadmap (`v0.9` → `v1.0 GA` → `v2.0`)](docs/roadmap.md) ([中文](docs/roadmap.zh-CN.md))
- [UI Prototype Archive (Web P0/P1 · Desktop · Mobile)](docs/design/prototypes/README.md) ([中文](docs/design/prototypes/README.zh-CN.md))
- [Implementation Status Matrix (M0–M7 + P1)](docs/implementation-status.md) ([中文](docs/implementation-status.zh-CN.md))
- [Verification & Delivery Report](docs/verification-report.md) ([中文](docs/verification-report.zh-CN.md))
- [ADR-0001: Technology Stack Baseline](docs/decisions/0001-stack.md) ([中文](docs/decisions/0001-stack.zh-CN.md))
- [ADR-0002: UI Prototype-First Gate](docs/decisions/0002-ui-prototype-first.md) ([中文](docs/decisions/0002-ui-prototype-first.zh-CN.md))
- [Changelog (`v0.1.0` → `v1.0.0` GA)](CHANGELOG.md) ([中文](CHANGELOG.zh-CN.md))
- [Tiered Edition & Feature Switchboard Guide](docs/guides/edition-management.md) ([中文](docs/guides/edition-management.zh-CN.md))
- [In-Place Upgrade, Backup & Rollback Manual](docs/guides/upgrade-and-rollback.md) ([中文](docs/guides/upgrade-and-rollback.zh-CN.md))
- [Production Security & Go-Live Checklist](docs/guides/production-security-checklist.md) ([中文](docs/guides/production-security-checklist.zh-CN.md))
- [Local Quickstart Guide](docs/guides/local-quickstart.md) ([中文](docs/guides/local-quickstart.zh-CN.md))
- [Server Deployment, Multi-Replica & Backup/Restore Guide](docs/guides/server-deployment.md) ([中文](docs/guides/server-deployment.zh-CN.md))
- [Plugin Development Guide](docs/guides/plugin-development.md) ([中文](docs/guides/plugin-development.zh-CN.md))
- [Cross-Client Build Guide](docs/guides/client-builds.md) ([中文](docs/guides/client-builds.zh-CN.md))

## Verification & Release Scripts

```bash
./scripts/verify-m0.sh                # M0 offline end-to-end CLI verification
./scripts/benchmark-arc20.sh          # ARC-20 binary size, RSS & multi-replica benchmark
./scripts/check-codegen.sh            # ARC-40 sqlc/SDK zero-drift & full rebuild check
./scripts/release.sh --version v1.0.0 # Multi-platform release packaging & smoke test
```
