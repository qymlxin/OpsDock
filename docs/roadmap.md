> **Language**: **English** | [简体中文](roadmap.zh-CN.md)

# OpsDock · Versioning Policy & Product Roadmap

> OpsDock follows **SemVer 2.0.0** (`vMAJOR.MINOR.PATCH`). This roadmap tracks MAJOR and MINOR milestones (`PATCH` versions are reserved exclusively for urgent bug fixes, security patches, and CI/packaging hotfixes with zero new features and zero new DB migrations).

## Released Foundation (`v0.1.0` – `v0.8.0`)

- **`v0.1.0` – `v0.1.1`**: M0–M7 Core Control Plane + P1 Core Modules (SQLite + PG16, Web/Desktop/Mobile, OIDC, Bilingual i18n, UI Prototypes).
- **`v0.2.0` – `v0.5.0`**: P1-Depth Governance, P2 Delivery Insights/Redis/CloudOps/OpsGov, and P3 Edge/Self-Healing/IaC/DR/Multi-Gateway.
- **`v0.6.1`**: Production Multi-Arch Docker (GHCR), Kubernetes Helm Chart, and Full-Platform Tauri 2 Desktop Releases (macOS `.app`, Linux `.deb`, Windows `NSIS .exe`).
- **`v0.7.0`**: 100% Appendix A Full Ecosystem Completion (SLO budgets, incidents/traces, MQ replay, multi-dialect/RLS, Nacos/GitOps, OS patching, CI quotas, rotation & self-audited export).
- **`v0.8.0`**: Web UX Overhaul (5-group sidebar, `⌘K` Command Palette, 4-step Onboarding + 1-click Demo Seeder, `PROD` guard banner, empty states & zero `en-US` leaks).

---

## Active Path to `v1.0.0` General Availability (GA)

### `v0.9.0` — Tiered Editions (`Personal` / `Team` / `Enterprise`), Dynamic Feature Switchboard & Pre-GA Hardening
- **Plugin-Driven Tiered Edition Engine**:
  - Official preset profiles (`configs/editions/{personal,team,enterprise}.yaml`) & CLI `opsdock edition show`.
  - Persisted, runtime-editable **Edition Feature Manifest & Switchboard** (SQLite + PG16 Goose v7): switch active edition (`personal` ↔ `team` ↔ `enterprise`), toggle individual features (`inherit` / `enabled` / `disabled`), and hot-update edition feature definitions via JSON import/export—RBAC-gated (`admin.edition.read` / `admin.edition.write`), audited, and enforced live on `/api/v1/capabilities` & server routes (`403 CAPABILITY_DISABLED`).
- **Clean Architecture Refactoring**:
  - Modularize `apps/web/src/App.tsx` (extract `LoginView` and clean shell composition) and keep strict `tests/arch/boundary_test.go` compliance.
- **Pre-GA Security & Production Readiness Hardening**:
  - Token-bucket rate limiting (`429 RATE_LIMITED`), security response headers, and `/api/v1/system/readiness-report` production self-check scorecard.

### `v0.10.0` — Visual RBAC Role Matrix, Controlled Audited Console & Production Ops Manuals
- **Visual RBAC Role & Binding Management**:
  - Persisted role definitions & user-role bindings (Goose v8 SQLite + PG16) synced live with Casbin (`owner`, `release_manager`, `operator`, `approver`, `auditor`, `viewer`) + interactive effective-permission simulator.
- **Controlled Audited Operations Console**:
  - Template/command audited session console with high-risk command blocker (`rm -rf /`, `mkfs`, `dd if=`, etc.), target-scoped RBAC enforcement, and immutable session transcript audit.
- **Production Operations Documentation**:
  - Bilingual Upgrade & Rollback Guide, Edition Management Guide, and Production Security Checklist.

### `v1.0.0-rc.1` → `v1.0.0` (GA Milestone)
- **Full-System Certification Test Battery**:
  - Clean `./scripts/check-codegen.sh` + Dual-DB SQLite/PG16 full suite + Live 7-Container Docker Integration + Full Chrome Playwright E2E across all 3 editions (`Personal` / `Team` / `Enterprise`) + CLI config matrix + local `./scripts/release.sh` tarball smoke check.
- **Contract Freeze & LTS Branch**:
  - Freeze OpenAPI `v1`, Go Plugin SDK `v1`, YAML config schema, and additive DB migration guarantee.
  - Publish `CHANGELOG.md` / `CHANGELOG.zh-CN.md`, tag `v1.0.0`, and establish `release/v1.0` maintenance branch.

---

## Post-GA Evolution (`v1.1.0` – `v2.0.0`)

| Version | Theme | Key Capabilities |
| --- | --- | --- |
| **`v1.1.0`** | Enterprise Multi-Tenant & Policy Engine | Org/team resource quotas, SAML 2.0 / LDAP / AD group sync, pluggable CEL/OPA approval policy rules |
| **`v1.2.0`** | Real-Time Observability & Live Streams | WebSocket live SSH/K8s terminal with session recording, real-time container log tail, topology-correlated root-cause view |
| **`v1.3.0`** | Out-of-Process Plugin Ecosystem | gRPC external plugin protocol (hot-load community plugins without recompiling `opsdock`), signed plugin index & `opsdock plugin` CLI |
| **`v1.4.0`** | Guardrailed AI Ops Copilot | Read-only change-risk analysis & Runbook advisor (Diff + SLO + Topology); strict zero-silent-mutation human-approval guardrail |
| **`v2.0.0`** | Multi-Control-Plane Federation | Cross-region autonomous control-plane federation, Plugin Protocol v2, removal of `v1.x` deprecated APIs/flags |
