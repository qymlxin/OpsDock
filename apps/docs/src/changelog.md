# Release Changelog

All notable releases are published on [GitHub Releases](https://github.com/qymlxin/OpsDock/releases) with full-platform binaries, Tauri 2 desktop installers, SHA-256 checksums, and multi-arch GHCR container images.

## `v1.2.0` — Standalone Governance Closure, Quotas, GPU Compute Ops & Live Executors

- **Governance Closure & `quota` Plugin (Goose v10 Dual-DB)**: Wired `releases` via `internal/ports` hooks to freeze windows, SLO error budgets, multi-stage approval quorum/deny, and HPA replica guards; wired dynamic role-based SQL masking & ticket RBAC; added workspace/project/principal `quota` plugin with `QUOTA_EXCEEDED` (HTTP `422`), JIT grant epoch invalidation + reaper, and unified `ActionCatalog`.
- **GPU Compute Ops Plugin Family (`gpu.*`)**: Added `gpu.inventory` (SSH `nvidia-smi`, pure-HTTP DCGM, K8s node labels via ports, offline sandbox), `gpu.quota` (card/VRAM/MIG quotas + TTL leases & preemption protection), `gpu.telemetry` (util/temp/ECC/XID monitoring, fault cordon, FinOps suggestions), in-place `example.model` VRAM/CUDA/engine preflight, and K8s `nvidia.com/gpu`/MIG + Docker `--gpus`.
- **De-Mocked Live Executors & Pluggable Adapters**: Multi-cluster per-target K8s kubeconfig, live Diff, true Rollback & PDB-safe node drain; opt-in `live` mode for Docker/systemd/PM2; `job.ssh` SHA-256 HostKey pinning & dual-DB persistent idempotency; controlled `job.shell`; audited console executor binding; `ScheduledJob` Cron loop; pluggable HTTP adapters for self-healing, cloud discovery, and RabbitMQ/Kafka. *Standalone ops control plane — zero AI integration in `v1.2.0`.*

## `v1.1.0` — Enterprise IAM, Epoch-Cached Casbin, True ABAC, Scoped PATs & 10-Line Config

- **Epoch-Cached Casbin Engine**: Per-workspace cached enforcer with monotonic epoch + store revision instant invalidation and 5s cross-replica safety TTL.
- **Enterprise IAM (Goose v9 Dual-DB)**: Hierarchical users & nested groups (`alice → pay-team → eng-dept`), explicit-deny-wins ABAC rules (`env=prod`), show-once SHA-256 scoped PATs (`opd_pat_...`), LDAP/SAML/Feishu/DingTalk directory sync dry-run/apply, and role-based SQL column masking.
- **10-Line Declarative Edition Config**: `edition: personal | team | enterprise` auto-expands canonical plugins + `plugins.extra`/`disable` overrides, workspace-scoped edition overrides, grouped checkbox role matrix, and unified system self-check.

## `v1.0.0` — General Availability (GA)

- **GA Contract Freeze**: Froze OpenAPI `v1`, `@opsdock/sdk`, Go Plugin SDK `v1`, YAML v1 config schema, and forward-only Goose v1–v8 dual-DB migrations.
- **LTS Maintenance Branch**: Established `release/v1.0` for zero-risk `v1.0.Z` patches.
- **Full Certification**: 13 Go test packages (SQLite + PostgreSQL 16), 7-container real Docker integration suite, real Chrome Playwright E2E across all 3 editions, 6 YAML config presets, and multi-platform release archive smoke test.

## `v0.10.0` — Visual RBAC Matrix & Controlled Audited Console

- Goose v8 dual-DB persistence + `rbacconsole` plugin with 6 builtin roles + custom roles synced live to Casbin and an effective-permission simulator.
- Controlled Audited Console with destructive-command guardrails (`rm -rf /`, `mkfs`, `dd if=`, `DROP DATABASE`) and immutable transcripts.
- Bilingual Production Ops Manuals (Edition Management, Upgrade & Rollback, Production Security Checklist).

## `v0.9.0` — Tiered Editions (`Personal` / `Team` / `Enterprise`) & Pre-GA Hardening

- Plugin-driven Tiered Edition Engine (`internal/modules/edition`, Goose v7), official presets (`configs/editions/*.yaml`), and `opsdock edition show` CLI.
- Live edition switching, per-feature 3-state overrides (`inherit` / `enabled` / `disabled`), and hot-updatable JSON Feature Manifests enforced by server `503 CAPABILITY_DISABLED`.
- Defense-in-depth HTTP headers, token-bucket rate limiter (`429 RATE_LIMITED`), and `/api/v1/system/readiness-report`.

## `v0.8.0` — Web UX, Onboarding & Command Palette

- 5-group capability-gated sidebar, `⌘K`/`Ctrl+K` Command Palette, 4-step Onboarding Guide + 1-click Demo Sandbox Seeder, high-contrast `PROD` target banner, `<EmptyState />`, and zero `en-US` i18n leaks.

## `v0.7.0` — 100% Appendix A Full Ecosystem Completion

- Closed all remaining 15 Appendix A requirements (SLO error budgets, incidents/traces, MQ DLQ replay, DB restore drills/dialects/RLS, Nacos/Apollo, CRD/ArgoCD GitOps, Caddy/Kong, OS patching, CI quotas, rotation & audited export).

## `v0.1.0` – `v0.6.1` — Core Control Plane, P1/P2/P3 & Full-Platform Packaging

- M0–M7 Core Control Plane, P1–P3 full modules, multi-arch GHCR Docker, Helm Chart, and macOS/Linux/Windows Tauri 2 desktop installers.
