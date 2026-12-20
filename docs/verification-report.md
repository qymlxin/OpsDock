> **Language**: **English** | [简体中文](verification-report.zh-CN.md)

# OpsDock · Verification & Delivery Report

> Covers the 7 mandatory delivery questions, ARC-20 local & multi-replica benchmarks, P1 dual-DB verification, and honest disclosure of external integrations pending live credentials.

## 1. Seven Core Architectural Answers

1. **How does the same binary run on one laptop and scale out to multi-replica servers?**  
   One `cmd/opsdock` binary is configured via YAML + `--roles`:
   - Laptop: `opsdock start --config configs/local.yaml` (or `configs/p1-full.yaml`) runs `api,scheduler,worker` in one process backed by SQLite WAL + exclusive file lock + one-time pairing token.
   - Server cluster: `opsdock migrate --config configs/server.yaml` (PostgreSQL advisory lock), then independently scale `--roles api`, `--roles scheduler`, and `--roles worker` against shared PostgreSQL 16 (verified with **6 real OS processes** in `tests/m2/multireplica_test.go`).

2. **How are plugins added, disabled, and updated with zero background side effects?**  
   Plugins implement `kernel.PluginFactory` and `kernel.Plugin`, are registered explicitly in `internal/bootstrap/`, and forbid `func init()` (`tests/arch/boundary_test.go`). Disabled plugins have `FactoryCalls == 0`, zero connections, and zero goroutines (verified for all core & P1 plugins). Disabling a running plugin drains active tasks via `DrainPlugin` and advances the shared `cluster_config` epoch.

3. **How do Web, Desktop, and Mobile view the same release, and who holds final authority?**  
   `api/openapi.yaml` (OpenAPI 3.1.1) generates `@opsdock/sdk` shared with `@opsdock/client-core` across Web (`apps/web`), Tauri 2 Desktop (`apps/desktop`), and React Native Mobile (`apps/mobile`). **Final execution authority always resides on the Go server**, re-verifying Casbin policies, workspace/target scope, dynamic temp grants, and approval `planDigest` on every call.

4. **How are crashes after external side effects reconciled without duplicate execution?**  
   Jobs carry stable `operationId`, DB-clock leases, and monotonic fencing tokens (`claim_generation`). Re-claimed jobs (`attempts > 1`) call `Deployer.Observe(opID)` first; stale generations are rejected by `WHERE claim_generation=?`; non-idempotent unknown outcomes pause in `result_unknown` with **zero automatic replays**.

5. **What ran live, what passed protocol contract tests, and what awaits external tenants?**  
   - **Live Verified**: M0–M7 full core, P1 Core + P1-Depth, P2-A (`v0.2.0`), P2-B (`v0.3.0`), P2-OpsGov (`v0.4.0`), P3 Edge/Self-Healing/IaC/DR/Multi-Gateway (`v0.5.0`), **100% Appendix A Full Ecosystem Completion (`v0.7.0`)**, and **Web UX, Onboarding & Command Palette Overhaul (`v0.8.0`)** on BOTH SQLite & real PG16 (`tests/{arch,m0,m1,m2,m3,m6,m7,p1,p2,p3,storage}`), **7/7 real Docker container E2E** (K3s v1.31.4, MySQL 8.4, PG 18 incl. `DB-09` diagnostics, OpenSSH incl. `OPS-08` SHA-256 file distribution, Prometheus 3.2, NGINX, Redis 8 governance, MinIO S3 SigV4), **2/2 real Chrome Playwright E2E** (M3 workbench + full P1/P2/P3 lazy module, onboarding, Demo Seeder, `⌘K` palette, `PROD` banner & zero `en-US` i18n leaks), production multi-arch `Dockerfile` / Helm Chart / `docker-compose.prod.yml`, and full-platform GitHub Actions CI + Release (`v0.1.0` – `v0.8.0` incl. macOS `.app`, Linux `.deb`, Windows `NSIS .exe` Tauri 2 desktop installers & GHCR multi-arch images).
   - **Protocol-Verified / Pending External Tenant**: OIDC IdP, Jenkins CI, DingTalk OA, Feishu OA, Kubernetes (`client-go`), Prometheus/Grafana (verified against local mock servers with real HTTP/HMAC/JWT crypto; awaiting live corporate tenant credentials).

6. **What files change when adding new connectors, and how is zero kernel intrusion proven?**  
   `ARC-39` added 4 offline plugins in an isolated commit touching only `internal/bootstrap/m7_example_plugins.go`, `plugins/examples/*`, and `tests/m7/extensibility_test.go` — **zero changes to `internal/kernel/`, `internal/modules/approvals/`, or `internal/modules/releases/`**.

7. **How are changed materials, impacted targets, stale approvals, and post-rollback state verified?**  
   `ReleasePlan` computes deterministic per-target `EffectiveBinding`, `changedRoles`, and `planDigest`. Any material, template, batch, override, policy, or `bindingRevision` change invalidates prior approvals (`APPROVAL_STALE`). Rollback targets only impacted targets and records verified actual versions and timeline events.

## 2. ARC-20 Benchmarks (Measured Locally)

Full raw output: [`docs/evidence/m7/benchmark-arc20.txt`](evidence/m7/benchmark-arc20.txt)

| Metric | Measured Value | Notes |
| --- | --- | --- |
| Host | Darwin 25.6.0 arm64 / 10 cores / 24 GiB RAM / Go 1.26.0 | Local machine |
| Standard Binary `bin/opsdock` | **77 MB** | Includes K8s `client-go`, `pgx`, `sqlite`, `casbin`, M0–M7 & all P1 plugins |
| Minimal Binary `bin/opsdock-minimal` (`-tags opsdock_minimal`) | **22 MB** | **71% smaller** (excludes K8s, PG, M6, P1) |
| Web Bundle `apps/web/dist` | **304 KB** (gzip JS 87.22 KB) | Lazy chunks: `LazyDiffViewer` (0.43 KB), `LazyP1Panels` (6.54 KB) |
| Tauri 2 macOS App `OpsDock.app` | **85.79 MiB** | Native app + bundled Go sidecar |
| Expo Android Hermes Bundle | **1.58 MB** | 547 bundled modules (`index-*.hbc`) |
| Cold Start / Idle RSS | **42–61 ms / ~40 MB RSS** | SQLite local modes |
| 6-Process PG16 Multi-Replica Suite | **3.34 s / 0 duplicate side effects** | 2 API + 2 Scheduler + 2 Worker + 1 stale-plugin Worker |

## 3. Honest External Integration Disclosure

- **Mobile live devices (`ARC-16` / `ARC-36`)**: React Native UI, Vitest 3/3, and Android Hermes export verified; live Android AVD & full Xcode iOS packaging await target environments.
- **Corporate SaaS / Cluster Connectors (`ARC-17..18`, `37..38`, `IAM-03/11`, `CI-01..02`, `RUN-01..02`, `OBS-01..02`)**: Verified via real HTTP/HMAC/JWT/`client-go` wire tests against local mock servers; live enterprise tenant credentials required for production tenant sign-off.
- **Windows / Linux Desktop Installers (`ARC-14`)**: macOS arm64 `.app`, Linux `.deb`, and Windows `NSIS .exe` installers are all built and published automatically on GitHub Actions release runners (`v0.6.1`+).
