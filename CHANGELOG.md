> **Language**: **English** | [简体中文](CHANGELOG.zh-CN.md)

# Changelog

All notable changes to OpsDock are documented here following **SemVer 2.0.0** and **Conventional Commits**.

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
