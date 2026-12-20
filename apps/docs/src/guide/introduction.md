# Introduction to OpsDock

**One Core. Endless Possibilities.**

OpsDock is an open-source, plugin-driven **unified operations and release control plane** built in Go, React, Tauri 2, and React Native. It solves a common operational dilemma: teams shouldn't have to maintain one fragile script stack for local/single-node work and a completely different heavy platform for multi-cluster enterprise delivery.

## Why OpsDock?

| Engineering Principle | How OpsDock Enforces It |
| --- | --- |
| **Local-to-Cluster Isomorphism** | One `opsdock` binary runs zero-dependency SQLite (`local`) on a laptop and scales out as independent `--roles api,scheduler,worker` replicas on PostgreSQL 16 (`server`). |
| **Zero-Side-Effect Plugins** | Every module is an explicit plugin factory validated as a DAG. Disabled plugins guarantee `FactoryCalls == 0`, zero connections, and zero background goroutines. |
| **Frozen Release Contracts** | Every release computes a deterministic per-target `EffectiveBinding` and SHA-256 `planDigest`. Any change to materials, overrides, batches, or target revisions invalidates stale approvals (`APPROVAL_STALE`). |
| **Defense-in-Depth Safety Friction** | High-contrast `PROD` target banners, blocked self-approvals, automatic `***MASKED***` SQL columns, zero auto-replay on `RESULT_UNKNOWN`, and an Audited Console blocking destructive commands. |
| **Tiered & Dynamically Switchable** | Ship one binary for **Personal**, **Team**, and **Enterprise** tiers with runtime feature switches (`inherit` / `enabled` / `disabled`) and hot-updatable JSON manifests. |

## Four Synchronized Clients, One Server Authority

All four official surfaces share a single OpenAPI 3.1.1 contract (`@opsdock/sdk`) and `@opsdock/client-core`:

- **Web Workbench (`apps/web`)**: Capability-gated 5-group sidebar, `⌘K` Command Palette, 4-step interactive onboarding + 1-click Demo Seeder, dark/light themes, and bilingual `zh-CN` / `en-US` UI.
- **Desktop App (`apps/desktop`)**: Native Tauri 2 installer for macOS (`.app`), Linux (`.deb`), and Windows (`NSIS .exe`) with an optional embedded Go sidecar and strict multi-instance epoch isolation.
- **Mobile App (`apps/mobile`)**: React Native / Expo on-call companion for inspecting releases and approvals with offline read-only lockout and background-resume revocation locking.
- **CLI (`opsdock`)**: Configuration checks, edition inspection, database migrations, online backup/restore, and headless daemon execution.

::: tip Server Is Always Final Authority
Frontend menus hide disabled capabilities for clarity, while the Go backend re-verifies Casbin RBAC, workspace/target scope, active edition gates, and approval `planDigest` on every API request.
:::

## Next Steps

- Start locally in 5 minutes with the [Quick Start Guide](/guide/quick-start).
- Compare [Personal, Team, and Enterprise Editions](/guide/editions).
- Read [System Architecture & Boundaries](/developer/architecture) to extend OpsDock.
