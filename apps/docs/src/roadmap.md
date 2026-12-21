# Product Roadmap

OpsDock follows strict **SemVer 2.0.0** (`vMAJOR.MINOR.PATCH`). This roadmap tracks MAJOR and MINOR milestones; PATCH versions (`v1.0.1`, `v1.0.2`, ...) are delivered on `release/v1.0` exclusively for bug fixes and security patches.

## Delivered (`v0.1.0` → `v1.1.0`)

- **`v0.1.0` – `v0.6.1`**: M0–M7 Core Control Plane, P1 Core & Depth Governance, P2 Delivery Insights / Redis / Multi-Cloud FinOps / S3 / OpsGov, P3 Edge / Self-Healing / IaC / DR / Multi-Gateway, GHCR multi-arch Docker, Helm Chart, and macOS/Linux/Windows Tauri 2 desktop installers.
- **`v0.7.0`**: 100% Appendix A Full Ecosystem Completion (SLO budgets, incidents/traces, MQ replay, multi-dialect/RLS, Nacos/GitOps, OS patching, CI quotas, rotation & audited export).
- **`v0.8.0`**: Web UX Overhaul (5-group sidebar, `⌘K` Command Palette, 4-step Onboarding + 1-click Demo Seeder, `PROD` banner, empty states & zero `en-US` leaks).
- **`v0.9.0`**: Tiered Editions (`Personal` / `Team` / `Enterprise`), dynamic Feature Switchboard, hot-updatable JSON manifests, rate limiting, security headers & Pre-GA Readiness Scorecard.
- **`v0.10.0`**: Visual RBAC Role Matrix (live Casbin sync), Controlled Audited Console (destructive command blocker + immutable transcript), and Production Ops Manuals.
- **`v1.0.0` (GA)**: Contract freeze (OpenAPI v1, Plugin SDK v1, Goose v1–v8), full certification suite pass, and `release/v1.0` LTS maintenance branch.
- **`v1.1.0` (Enterprise IAM & Declarative Config)**: Epoch-cached Casbin engine, hierarchical users & nested groups, explicit-deny ABAC attribute rules, scoped SHA-256 PATs, LDAP/SAML/Feishu/DingTalk directory sync, role-based SQL masking, workspace edition overrides, grouped checkbox role matrix, 4-layer CD navigation IA & 10-line declarative edition YAML.

## Active & Upcoming (`v1.2.0` → `v2.0.0`)

| Version | Theme | Key Planned Capabilities |
| --- | --- | --- |
| **`v1.2.0`** | Standalone Governance, Quotas, GPU Compute Ops & Live Executors | Release governance hooks (freeze windows, SLO error budgets, multi-stage approvals, HPA guard), role-based SQL masking & ticket authz, workspace edition/quota enforcement (`quota` plugin + `QUOTA_EXCEEDED`), GPU Compute Ops plugin family (`gpu.inventory`, `gpu.quota`, `gpu.telemetry`, model VRAM/CUDA/engine preflight, K8s `nvidia.com/gpu`/MIG & Docker `--gpus`), and de-mocked live executors (multi-cluster K8s, Docker/systemd/PM2 live mode, SSH HostKey & persistent idempotency, controlled shell, audited console executor binding, Cron scheduler loop, pluggable self-heal/cloud/MQ adapters). *Standalone ops control plane — no AI integration in v1.2.0.* |
| **`v1.3.0`** | Real-Time Observability & Live Streams | WebSocket live SSH/K8s terminal with session recording, real-time container log tail, topology-correlated root-cause view |
| **`v1.4.0`** | Out-of-Process Plugin Ecosystem | gRPC external plugin protocol (hot-load community plugins without recompiling `opsdock`), signed plugin index & `opsdock plugin` CLI |
| **`v1.5.0`** | Guardrailed AI Ops Copilot | Read-only change-risk analysis & Runbook advisor combining Diff + SLO + Topology; strict zero-silent-mutation human-approval guardrail |
| **`v2.0.0`** | Multi-Control-Plane Federation | Cross-region autonomous control-plane federation, Plugin Protocol v2, cleanup of `v1.x` deprecated APIs |
