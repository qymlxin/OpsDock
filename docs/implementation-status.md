> **Language**: **English** | [简体中文](implementation-status.zh-CN.md)

# OpsDock · Implementation Status Matrix

> Tracks all 40 initial architectural acceptance items (`ARC-01`–`ARC-40`), 28 P0 product requirements, and P1 core business extensions with verified commands, test paths, and honest external-integration status.

## Summary

- **Phase 1 (M0–M7 Complete Local Closure)**: 100% verified — OIDC Discovery/JWKS RS256 auth, M6 plugin `Register()` + HTTP wiring, real PostgreSQL 16 `pg_dump`/`psql` recovery-mode regression, `sqlcgen` runtime wiring, M2 SSE expired-cursor `reload_required` & external single-invocation assertion, Web interactive forms + lazy diff chunk + real Chrome Playwright E2E screenshots (`docs/evidence/m3/*.png`), real Tauri 2 macOS `OpsDock.app` (`85.79 MiB`), real React Native / Expo mobile UI + Android Hermes bundle (`index-*.hbc`, `1.58 MB`), bilingual system i18n (`zh-CN` default / `en-US`), bilingual docs (English default / `*.zh-CN.md`), and GitHub Actions CI/Release + multi-platform `scripts/release.sh`.
- **Phase 2 (P1 Core + P1-Depth Governance)**: Verified on **both SQLite and real PostgreSQL 16** (`tests/p1/p1_acceptance_test.go`, `tests/p1/p1_depth_test.go`) — Hosts & controlled batch jobs (`OPS-01..06`), host deployers (`deploy.docker`, `deploy.systemd`, `deploy.pm2`), database governance & read-only masked SQL workbench / approval-bound SQL tickets (`DB-01..08`), temporary grants & break-glass (`IAM-07/10`), Feishu OA approval (`IAM-11`), gateway canary routing & NGINX preview (`GW-01..03`, `REL-08`), built-in CI, freeze windows, drift detection, global authz-filtered search (`CI-04..07`, `REL-09..10`, `CAT-06`), topology impact (`CAT-05`), multi-stage countersign policies (`IAM-09`), alert dedup & maintenance silences (`OBS-05`), platform self-monitoring (`PLT-05`), HPA conflict guard (`RUN-03`), and lazy Web UI (`LazyP1Panels`, `LazyGovernancePanels`).
- **Phase 3 (P2-A Delivery Insights & Redis + P2-B Multi-Cloud FinOps, S3/MinIO & Platform Ops)**: Verified on **both SQLite and real PostgreSQL 16** (`tests/p2/p2_insights_test.go`, `tests/p2/p2_cloudops_test.go`, Goose v4 `0004_p2_modules.sql`) + live Docker Redis 8 & MinIO S3 containers — DORA metrics with retry-dedup denominator (`REL-12`), cross-service frozen release trains (`REL-11`), multi-arch ARM64/AMD64 guard (`CI-08`), pure-Go RESP2 Redis datasource plugin with prefix/command guard (`DB-12`), read-only-by-default multi-cloud accounts & cost allocation / unallocated / idle>=14d / public-exposure scanner with zero auto-delete (`CLD-01..07`), pure-Go AWS SigV4 S3/MinIO plugin (`CLD-06`), feature flags (`TPL-09`), SHA-256 API consumers & instant revocation (`GW-07`), runbooks (`PLT-09`), non-mutating IAM policy dry-run simulation (`IAM-13`), regenerated `@opsdock/sdk` (zero drift), and capability-gated lazy Web UI (`LazyP2InsightsPanel` 6.35 kB, `LazyCloudOpsPanel` 7.52 kB).
- **Verification Snapshot**:
  - `./scripts/check-codegen.sh` → **ALL PASS** (sqlc zero-diff, OpenAPI SDK zero-drift, Go `-mod=readonly` build + 10 test packages PASS, `opsdock-minimal` 22 MB, pnpm frozen-lockfile + typecheck + Vitest 11/11 + Web build + boundary check PASS, Desktop Rust `cargo test` 4/4 PASS)
  - `go test -tags docker_integration -v ./tests/integration/...` → **ALL 7/7 REAL-CONTAINER E2E PASS (6.81s)** against `deploy/test-stack/docker-compose.yml` (real K3s Kubernetes v1.31.4 `dryRun=All`/Apply/Observe/Rollback, real MySQL 8.4 & PostgreSQL 18 masked SELECT + DML tickets, real Alpine OpenSSH `job.ssh`, real Prometheus 3.2 `healthy`/`unhealthy`/`missing_metrics`, real NGINX `nginx -t`/reload/proxy, real Redis 8 read-only prefix/command governance, real MinIO S3 SigV4 CreateBucket/PutObject/GetObject/ListBuckets + RO-guard)
  - `pnpm --filter @opsdock/web e2e` → **PASS** (real Chrome E2E + 3 screenshots)
  - `./scripts/release.sh --version v0.1.0` → **PASS** (5 OS/arch tarballs/zips + Web tarball + `SHA256SUMS.txt` + live extracted tarball smoke test)

## Architectural Acceptance (ARC-01 – ARC-40)

| Milestone | Items | Status | Evidence |
| --- | --- | --- | --- |
| **M0** (`ARC-01..03`, `21..24`) | 7 | **Verified** | `tests/arch/boundary_test.go`, `tests/m0/m0_acceptance_test.go`, `scripts/verify-m0.sh` |
| **M1** (`ARC-04..06`, `25..31`) | 10 | **Verified** | `tests/m1/m1_acceptance_test.go` (12/12 `D01`–`D12` vectors, DAG/drain/rollback/unknown zero-replay) |
| **M2** (`ARC-07..12`, `32..33`) | 8 | **Verified** | `tests/storage/contract_test.go` (SQLite+PG16), `tests/m2/multireplica_test.go` (6 real OS processes) |
| **M3** (`ARC-13`, `ARC-34`) | 2 | **Verified** | `api/openapi.yaml`, `@opsdock/sdk` zero-drift, `packages/client-core` 6/6, real Chrome Playwright E2E + `docs/evidence/m3/*.png` |
| **M4** (`ARC-14..15`, `ARC-35`) | 3 | **Verified** (macOS arm64) | Real Tauri 2 `OpsDock.app` (`85.79 MiB`), Rust `cargo test` 4/4, `apps/desktop/tests/isolation.test.ts` (Windows/Linux packaging pending target OS) |
| **M5** (`ARC-16`, `ARC-36`) | 2 | **Pending Live Device** | Real React Native 0.76 + Expo 52 UI, Vitest 3/3, real Android Hermes export (`1.58 MB`); live AVD & full Xcode iOS pending target environment |
| **M6** (`ARC-17..18`, `37..38`) | 4 | **Pending External Tenant** | Real `k8s.io/client-go`, Jenkins, DingTalk, Feishu, Prometheus/Grafana protocol clients + HTTP routes + mock server tests PASS; live corporate tenants pending credentials |
| **M7** (`ARC-19..20`, `39..40`) | 4 | **Verified** | SQLite + real PG16 backup/restore recovery-mode PASS, `docs/evidence/m7/benchmark-arc20.txt`, `ARC-39` 4-plugin zero-kernel-change commit, `./scripts/check-codegen.sh` ALL PASS |

## P0 Product Requirements (28 Items)

- **Verified Locally (20 items)**: `CAT-01..03`, `CI-03`, `TPL-01..03`, `REL-01..06`, `IAM-01..02`, `IAM-04..06`, `PLT-01..02` (including OIDC Discovery/JWKS RS256 and dual SQLite/PG16 backup & recovery).
- **Protocol-Verified / Pending External Tenant (8 items)**: `CI-01..02` (Jenkins), `RUN-01..02` (Kubernetes cluster), `IAM-03` (DingTalk OA), `OBS-01..02` (Prometheus/Grafana), `PLT-03` (external webhook channels).

## P1 Core Business Modules (Dual-DB SQLite + PostgreSQL 16 Verified)

| ID | Module / Capability | Status | Evidence |
| --- | --- | --- | --- |
| `OPS-01..06` | Host inventory, versioned job templates & controlled batch execution (`job.shell`) | **Verified** | `internal/modules/ops`, `plugins/jobs/shell`, `tests/p1/p1_acceptance_test.go` (SQLite + PG16, incl. `RESULT_UNKNOWN` zero-replay) |
| `RUN-04..06` | Host deployers: `deploy.docker`, `deploy.systemd`, `deploy.pm2` | **Verified** | `plugins/deploy/{docker,systemd,pm2}`, `tests/p1` (Render/Diff/Preflight/Apply/Observe/Rollback) |
| `DB-01..08` | DataSources, table allowlist, read-only masked SQL workbench (`***MASKED***`) & approval-bound SQL tickets | **Verified** | `internal/modules/database`, `plugins/datasource/{sqlite_ds,postgres_ds}`, real SQLite & real PG16 queries + DML tickets in `tests/p1` |
| `IAM-07/10` | Temporary grants, automatic expiry reclaimer & emergency break-glass (`reviewNeeded=true`) | **Verified** | `internal/modules/access`, live Casbin allow/reclaim/403 verified in `tests/p1` (SQLite + PG16) |
| `IAM-11` | Feishu / Lark OA approval plugin | **Pending External Tenant** | `plugins/approval/feishu`, `TestP1_FeishuApprovalPlugin_HTTPAndHMAC` PASS |
| `GW-01..03` / `REL-08` | Gateway domains, canary routing weights & NGINX config preview | **Verified** | `internal/modules/gateway`, `tests/p1` (SQLite + PG16) |
| `CI-04..07` / `REL-09..10` / `CAT-06` | Built-in lightweight CI + SBOM digest, freeze windows, drift detection & authz-filtered global search | **Verified** | `internal/modules/ci`, `tests/p1` (SQLite + PG16, zero unauthorized leak) |
| `CAT-05` / `IAM-09` / `OBS-05` / `PLT-05` / `RUN-03` | P1-Depth Governance: resource dependency & blast-radius impact graph, multi-stage countersign approval policies, alert deduplication & maintenance silences, platform self-monitoring metrics, HPA manual-scale conflict guard | **Verified** | `internal/modules/governance`, `0003_p1_depth.sql`, `tests/p1/p1_depth_test.go` (SQLite + PG16), `LazyGovernancePanels.tsx` (4.03 kB), prototype `docs/design/prototypes/web-p1-depth.html` |
| `REL-11..12` / `CI-08` / `DB-12` | P2-A Delivery Insights & Redis: DORA metrics (retry-dedup denominator), cross-service release trains, multi-arch ARM64/AMD64 guard, pure-Go RESP2 Redis read-only governance & prefix isolation | **Verified** | `internal/modules/insights`, `plugins/datasource/redis_ds`, `0004_p2_modules.sql`, `tests/p2/p2_insights_test.go` (SQLite + PG16), live Docker Redis 8 E2E, `LazyP2InsightsPanel.tsx` (6.35 kB), prototype `web-p2-delivery-redis.html` |
| `CLD-01..07` / `TPL-09` / `GW-07` / `PLT-09` / `IAM-13` | P2-B Multi-Cloud FinOps, S3/MinIO & Platform Ops: read-only cloud accounts, cost allocation & unallocated/idle/public scanner (zero auto-delete), pure-Go SigV4 S3/MinIO plugin, feature flags, SHA-256 API consumers & revocation, runbooks, non-mutating IAM policy dry-run | **Verified** | `internal/modules/cloudops`, `plugins/cloud/s3_store`, `tests/p2/p2_cloudops_test.go` (SQLite + PG16 + disabled=0), live Docker MinIO S3 E2E, `LazyCloudOpsPanel.tsx` (7.52 kB), prototype `web-p2-cloud-ops.html` |
| **i18n & Prototypes** | Bilingual UI (`zh-CN` default / `en-US`), bilingual docs (EN default / `*.zh-CN.md`), archived UI prototypes | **Verified** | `packages/client-core/src/i18n.ts` (100% key parity test), `internal/kernel/i18n.go`, `docs/design/prototypes/` |
