> **Language**: **English** | [简体中文](roadmap.zh-CN.md)

# OpsDock · Versioning Policy & Product Roadmap

> OpsDock follows **SemVer 2.0.0** (`vMAJOR.MINOR.PATCH`). This roadmap tracks MAJOR and MINOR milestones (`PATCH` versions are reserved exclusively for urgent bug fixes, security patches, and CI/packaging hotfixes with zero new features and zero new DB migrations).

## Released Milestones (`v0.1.0` – `v1.2.0`)

- **`v0.1.0` – `v0.5.0`**: M0–M7 Core Control Plane, P1 Core & Depth Governance, P2 Delivery Insights / Redis / Multi-Cloud FinOps / S3 / OpsGov, and P3 Edge / Self-Healing / IaC / DR / Multi-Gateway.
- **`v0.6.1`**: Production Multi-Arch Docker (GHCR), Kubernetes Helm Chart, and Full-Platform Tauri 2 Desktop Releases (macOS `.app`, Linux `.deb`, Windows `NSIS .exe`).
- **`v0.7.0`**: 100% Appendix A Full Ecosystem Completion (SLO budgets, incidents/traces, MQ replay, multi-dialect/RLS, Nacos/GitOps, OS patching, CI quotas, rotation & self-audited export).
- **`v0.8.0`**: Web UX Overhaul (5-group sidebar, `⌘K` Command Palette, 4-step Onboarding + 1-click Demo Seeder, `PROD` guard banner, empty states & zero `en-US` leaks).
- **`v0.9.0`**: Tiered Editions (`Personal` / `Team` / `Enterprise`), dynamic Feature Switchboard, hot-updatable JSON manifests, rate limiting (`429 RATE_LIMITED`), security response headers & Pre-GA Readiness Scorecard.
- **`v0.10.0`**: Visual RBAC Role Matrix (live Casbin sync), Controlled Audited Console (destructive command blocker + immutable transcript), and Production Ops Manuals.
- **`v1.0.0` (GA)**: Contract freeze (OpenAPI `v1`, Go Plugin SDK `v1`, Goose v1–v8), full certification suite pass, and `release/v1.0` LTS maintenance branch.
- **`v1.1.0` (Enterprise IAM & Declarative Config)**: Epoch-cached Casbin engine, hierarchical users & nested groups, explicit-deny ABAC attribute rules, scoped SHA-256 PATs, LDAP/SAML/Feishu/DingTalk directory sync, role-based SQL masking policies, workspace edition overrides, grouped checkbox role matrix, 4-layer CD navigation IA, and 10-line declarative edition YAML.

---

## Released Highlight: `v1.2.0` — Standalone Ops Governance, Quotas, GPU Compute Ops & Live Executors

> Positioning: Standalone operations and resource control plane (**no AI integration in `v1.2.0`**). Every new capability ships as an `opsdock.plugin/v1` plugin with dual-storage SQLite + PostgreSQL 16 parity and zero-drift OpenAPI/SDK contracts.

1. **Governance Closure & Resource Quota Plugin (`quota`)**:
   - Wire `releases` via `internal/ports` hooks to enforce change freeze windows, SLO error budgets, multi-stage approval policies (countersign quorum & deny rules), and HPA replica guards.
   - Connect `database` to `EnterpriseIAMStore` for role-based dynamic SQL column masking and enforce complete RBAC authz on SQL tickets.
   - Enforce workspace-scoped edition overrides & resource quotas in `/api/v1/capabilities` and HTTP route gates; trigger instant Casbin epoch cache invalidation + multi-workspace scheduled reaping for temporary grants (`access`); unify `ActionCatalog` and `capabilities` action keys.
   - Add dual-DB `quota` plugin (`quota.control`, mounted under Security & System / System & Editions) enforcing workspace/project/principal resource quotas, job concurrency ceilings, and per-release blast-radius limits with a dedicated `QUOTA_EXCEEDED` (`403`/`422`, distinct from `429 RATE_LIMITED`) error contract and bilingual i18n.
2. **GPU Compute Ops Plugin Family (`gpu.*`, Infrastructure)**:
   - `gpu.inventory`: node/card/VRAM/CUDA/MIG/health inventory via SSH `nvidia-smi`, pure-HTTP DCGM exporter, K8s node label discovery via ports, and offline sandbox mode.
   - `gpu.quota`: card count, VRAM, and MIG slice quotas with TTL-bound GPU lease request, renewal, automatic expiry reclamation, and preemption protection.
   - `gpu.telemetry`: GPU utilization, temperature, ECC error, and XID fault monitoring, faulty-card cordon/drain marking, and idle-card FinOps recommendations.
   - Consolidate existing `example.model` cleanly (no parallel duplicate plugins) with model VRAM/CUDA/inference-engine compatibility preflight, and enhance `deploy.kubernetes` (`nvidia.com/gpu`, MIG profiles) and `deploy.docker` (`--gpus`).
3. **Executor De-Mocking (Live Execution Alongside Sandbox)**:
   - `deploy.kubernetes`: multi-cluster per-target kubeconfig loading, full Manifest rendering, live cluster Diff, safe node cordon/eviction respecting PDBs, and live HPA awareness.
   - `deploy.docker` / `deploy.systemd` / `deploy.pm2`: add opt-in `live` execution mode while preserving deterministic `sandbox` / statefile mode.
   - `job.ssh` / `job.shell` & Audited Console: add SSH HostKey fingerprint verification and persistent cross-restart idempotency, controlled `job.shell` execution, and wire `rbacconsole` audited sessions to real `ports.JobExecutor`.
   - Scheduler & Pluggable Adapters: drive `ScheduledJob` via a real scheduler Cron loop, and introduce pluggable real adapters for self-healing remediation, multi-cloud providers, and MQ brokers.

---

## Post-`v1.2.0` Evolution (`v1.3.0` – `v2.0.0`)

| Version | Theme | Key Capabilities |
| --- | --- | --- |
| **`v1.3.0`** | Real-Time Observability & Live Streams | WebSocket live SSH/K8s terminal with session recording, real-time container log tail, topology-correlated root-cause view |
| **`v1.4.0`** | Out-of-Process Plugin Ecosystem | gRPC external plugin protocol (hot-load community plugins without recompiling `opsdock`), signed plugin index & `opsdock plugin` CLI |
| **`v1.5.0`** | Guardrailed AI Ops Copilot | Read-only change-risk analysis & Runbook advisor (Diff + SLO + Topology); strict zero-silent-mutation human-approval guardrail |
| **`v2.0.0`** | Multi-Control-Plane Federation | Cross-region autonomous control-plane federation, Plugin Protocol v2, removal of `v1.x` deprecated APIs/flags |
