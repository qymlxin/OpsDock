> **Language**: **English** | [简体中文](CHANGELOG.zh-CN.md)

# Changelog

All notable changes to OpsDock are documented here following **SemVer 2.0.0** and **Conventional Commits**.

## [v1.2.0] — Standalone Governance Closure, Resource Quotas, GPU Compute Ops & Live Executors

> Positioning: Standalone operations and resource control plane (**no AI integration in `v1.2.0`**). Every new capability ships as an `opsdock.plugin/v1` plugin with SQLite + PostgreSQL 16 dual-storage parity (Goose v10) and zero-drift OpenAPI/SDK contracts.

### Governance Closure & Resource Quota Plugin (`quota`)
- **Release Governance Hooks**: Wired `releases` via `internal/ports` hooks to enforce change freeze windows, SLO error budgets, multi-stage approval quorum & explicit-deny policies, and HPA replica guards without lateral module imports.
- **Database Dynamic SQL Masking & Ticket Authz**: Connected `database` to `EnterpriseIAMStore` for role-based dynamic SQL column masking and enforced complete RBAC authorization on SQL ticket submission, review, and listing.
- **Workspace-Aware Edition/Quota Gating & JIT Reaper**: Wired workspace-scoped edition overrides and resource quotas into `/api/v1/capabilities` and HTTP route middleware; `access` temporary grants now invalidate Casbin epoch cache instantaneously and auto-reclaim expired grants across workspaces; unified `ActionCatalog` and `capabilities` action keys.
- **Dual-DB Resource Quota Plugin (`quota`)**: Added `quota_rules` (Goose v10) supporting workspace/project/principal resource quotas, job concurrency ceilings, and per-release blast-radius limits with dedicated error code `QUOTA_EXCEEDED` (HTTP `422`, distinct from `429 RATE_LIMITED`), bilingual i18n, and Web Quota panel.

### GPU Compute Ops Plugin Family (`gpu.*`) & Model Preflight
- **`gpu.inventory`**: Unified node/card/VRAM/CUDA/MIG/health ledger supporting SSH `nvidia-smi` CSV, pure-HTTP DCGM exporter metrics, Kubernetes node labels via `ports.K8sClusterInspector` (zero `k8s.io/` leaks outside `plugins/deploy/kubernetes/`), and offline sandbox mode.
- **`gpu.quota`**: Card count, VRAM, and MIG slice quotas with TTL-bound GPU lease request, renewal, automatic expiry reclamation, and preemption protection (`QUOTA_EXCEEDED` enforcement).
- **`gpu.telemetry`**: Utilization, temperature, ECC SBE/DBE, and XID fault ingestion, faulty-card cordon/uncordon marking, and idle-card FinOps recommendations.
- **In-Place `example.model` Evolution & GPU Deploy Specs**: Evolved `plugins/materials/model` in-place (avoiding duplicate parallel model plugins) with VRAM/CUDA/inference-engine/MIG compatibility preflight, and enhanced `deploy.kubernetes` (`nvidia.com/gpu`, `nvidia.com/mig-*`) and `deploy.docker` (`--gpus`).

### Executor De-Mocking (Live Execution Alongside Sandbox)
- **Multi-Cluster Kubernetes Deployer**: Per-target `kubeconfigRef` / context / host+token loading via `SecretStore`, full Deployment + Service + ConfigMap rendering, live cluster unified Diff, label-scoped `Observe`, true `previous`-version `Rollback`, and PDB-safe `CordonAndEvictNode`.
- **Host Deployers & Hardened Job Executors**: Added opt-in `live` execution mode (retaining `sandbox` default) for `deploy.docker`, `deploy.systemd`, and `deploy.pm2`; hardened `job.ssh` with SHA-256 HostKey fingerprint verification and cross-restart dual-DB persistent idempotency (`job_idempotency_records`); added controlled `live` mode & allowlist for `job.shell`; bound `rbacconsole.ExecCommand` to real `ports.JobExecutor`.
- **Cron Scheduler & Pluggable External Adapters**: Connected `ScheduledJob` to a real scheduler Cron loop (holding missed dangerous windows in `pending_confirmation`) and wired pluggable real adapters for self-healing remediation (`edgeauto`), HTTP cloud asset discovery (`cloudops`), configurable S3 SigV4 region, and RabbitMQ/Kafka HTTP broker inspection & controlled DLQ replay (`ecosystem`).

## [v1.1.0] — Enterprise IAM, Epoch-Cached Casbin, True ABAC, Scoped PATs & 10-Line Declarative Config

### Enterprise IAM, Performance & Governance
- **Epoch-Cached Casbin Engine**: Upgraded `internal/platform/authz` with per-workspace cached `*casbin.Enforcer`, monotonic policy epoch + atomic store revision instant invalidation (0ms on local mutations), and 5s cross-replica safety TTL — eliminating per-request DB rule reloads.
- **Hierarchical Users & Nested Groups (Goose v9 Dual-DB)**: Added `iam_users`, `iam_groups`, and `iam_group_members` across SQLite and PostgreSQL 16 with cycle-safe recursive ancestor inheritance (`alice → pay-team → eng-dept`).
- **True ABAC Attribute Policies**: Added `iam_abac_rules` matching live target attributes (`environment`, `isProduction`, `tier`, `owner`); **explicit `deny` always overrides inherited `allow`**.
- **Scoped Service Accounts & Personal Access Tokens (PAT)**: Added `iam_tokens` (`opd_pat_...`, plaintext shown once, SHA-256 stored) integrated into `identity.Service.Authenticate()` with strict action & target-scope intersection and instant revocation (`401`).
- **Enterprise Directory Sync & Role-Based SQL Masking**: Added dry-run preview & apply endpoints for LDAP/AD/SAML 2.0/Feishu/DingTalk group→role mapping (`POST /api/v1/iam/directory-sync/{preview,apply}`) and per-role SQL column masking policies (`iam_field_mask_policies`).

### Ultra-Clean Declarative Configuration & UX
- **10-Line Declarative Edition Config**: Setting `edition: personal | team | enterprise` automatically expands canonical plugins (automatically omitting `approval.sandbox` in `profile=server`), with concise `plugins.extra` / `plugins.disable` incremental diffs — cutting `configs/editions/*.yaml` by ~75%.
- **Workspace-Scoped Edition Overrides & System Self-Check**: Added `workspace_edition_overrides` (`GET/PUT /api/v1/edition/workspaces/{ws}`) and `GET /api/v1/system/settings/check` surfacing live Casbin cache telemetry.
- **Visual Checkbox Role Matrix & Prototype Audit**: Replaced raw action text input with a grouped visual checkbox role matrix, completed full 15-screen prototype preview archive audit, and published `docs/architecture/enterprise-gap-triage.md`.

## [v1.0.0] — General Availability (GA)

### Contract Freeze & Production Certification
- **GA Contract Freeze**: Froze OpenAPI `v1` (`api/openapi.yaml`), `@opsdock/sdk`, Go Plugin SDK `v1`, YAML config schema v1, and forward-only additive DB migrations (Goose v1–v8 across SQLite & PostgreSQL 16).
- **LTS Maintenance Branch**: Established `release/v1.0` for zero-risk `v1.0.Z` security and bugfix patches.
- **Full-System Certification Passed**:
  - `./scripts/check-codegen.sh` (sqlc zero-diff, SDK zero-drift, 13 Go test packages on SQLite + PostgreSQL 16, minimal build, frontend typecheck/Vitest/Vite/boundary checks, Rust Tauri 2 tests 4/4).
  - Live 7-Container Docker Integration Suite (K3s v1.31.4, MySQL 8.4, PostgreSQL 18, OpenSSH, Prometheus 3.2, NGINX, Redis 8, MinIO S3).
  - Real Google Chrome Playwright E2E across `Personal` / `Team` / `Enterprise` editions, Onboarding, `⌘K`, Visual RBAC, Audited Console, Dual-Target Diff & Rollback, and zero `en-US` leaks.
  - All 6 YAML presets (`m0-local`, `local`, `p1-full`, `editions/{personal,team,enterprise}`) verified via CLI + `./scripts/verify-m0.sh`.

## [v0.10.0] — Visual RBAC Matrix, Controlled Audited Console & Ops Manuals
- Added Goose v8 dual-DB persistence and `rbacconsole` plugin (`GET/POST /api/v1/rbac/roles`, `/api/v1/rbac/bindings`, `POST /api/v1/rbac/check`, `/api/v1/console/sessions`, `/exec`, `/transcript`).
- Live Casbin policy sync for 6 builtin roles (`owner`, `release_manager`, `approver`, `operator`, `auditor`, `viewer`) + custom roles + effective permission simulator.
- Controlled Audited Console with dangerous-command guardrail (`rm -rf /`, `mkfs`, `dd if=`, `DROP DATABASE`, etc.) and immutable transcript audit.
- Published bilingual Production Ops Manuals: Edition Management, Upgrade & Rollback, and Production Security Checklist.

## [v0.9.0] — Tiered Editions (`Personal` / `Team` / `Enterprise`), Feature Switchboard & Pre-GA Hardening
- Added plugin-driven Tiered Edition Engine (`internal/modules/edition`, Goose v7) with official presets (`configs/editions/{personal,team,enterprise}.yaml`) and `opsdock edition show` CLI.
- Added runtime live edition switching, per-feature 3-state overrides (`inherit` / `enabled` / `disabled`), and hot-updatable JSON Feature Manifests enforced by server middleware (`503 CAPABILITY_DISABLED`) & `/api/v1/capabilities`.
- Added Pre-GA security hardening: defense-in-depth headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`), configurable token-bucket rate limiter (`429 RATE_LIMITED`), and `/api/v1/system/readiness-report` scorecard.
- Codified SemVer 2.0.0 versioning standards and bilingual `docs/roadmap.md`.

## [v0.8.0] — Web UX, Onboarding & Command Palette Overhaul
- 5-group capability-gated sidebar, `⌘K`/`Ctrl+K` Command Palette, 4-step interactive Workbench Onboarding Guide + 1-click Demo Sandbox Seeder, high-contrast `PROD` target context banner, `<EmptyState />` guidance, mode-tabbed login, and 100% `en-US` i18n parity.

## [v0.7.0] — 100% Appendix A Full Ecosystem Completion
- Closed all remaining 15 Appendix A requirements (Goose v6): SLO error budgets (`OBS-09`), incidents & masked traces (`OBS-07/08`), Kafka/RabbitMQ controlled DLQ replay (`DB-14`), restore drills / multi-dialect matrix / RLS (`DB-10/11/13`), Nacos/Apollo drift (`TPL-08`), CRD & ArgoCD GitOps (`RUN-10/11`), Caddy/Kong policies (`GW-04/05`), OS patch batches (`OPS-09`), CI runner quotas (`CI-09`), credential rotation (`IAM-08`), and self-audited SHA-256 export (`IAM-12`).

## [v0.1.0] – [v0.6.1] — Core Control Plane, P1/P2/P3 Modules & Full-Platform Packaging
- M0–M7 Core Control Plane (SQLite + PG16 multi-replica, 12/12 `D01`–`D12` vectors, OIDC, Tauri 2 Desktop, React Native Mobile, bilingual i18n, UI prototype archive).
- P1 Core + P1-Depth, P2 Delivery Insights / Redis / Multi-Cloud FinOps / S3 / OpsGov, P3 Edge / Self-Healing / IaC / DR / Multi-Gateway.
- Multi-arch GHCR Docker images, Kubernetes Helm Chart, and automated macOS `.app` / Linux `.deb` / Windows `NSIS .exe` Tauri 2 releases.
