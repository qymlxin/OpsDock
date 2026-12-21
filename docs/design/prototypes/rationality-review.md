> **Language**: **English** | [简体中文](rationality-review.zh-CN.md)

# OpsDock · UI Prototype Rationality Review

> Scope: Web Core Workbench (P0), Web P1 Extension Panels, Desktop Tauri 2 Shell, Mobile React Native App, and Bilingual i18n (`zh-CN` default / `en-US`).

## 1. Evaluation Criteria

1. **Operational Information Density**: High-signal engineering layout surfacing instance, workspace, target/environment context, pending approvals, and recent release states immediately without marketing fluff.
2. **High-Risk Safety Friction**: Clear `PROD` banners, mandatory frozen `planDigest` and diff review before release, target-scoped rollback, read-only/write SQL separation, self-approval blocks, and mandatory post-incident review badges on emergency break-glass grants.
3. **Capability-Driven Visibility**: Disabled plugins never leave broken menu entries; P1 modules load in a separate lazy chunk (`LazyP1Panels`).
4. **Bilingual i18n Usability**: Default runtime UI locale is Simplified Chinese (`zh-CN`) with instant one-click switching to English (`en-US`) in both login and workspace views (Web, Desktop, Mobile) without losing unsaved state.
5. **Cross-Instance, Degradation & Offline Safety**: Epoch guard drops stale responses across same-ID targets; unknown required schema widgets degrade to read-only and block save; mobile offline mode disables all writes with zero auto-replay queue.

## 2. Client-by-Client Sign-Off

| Surface | Prototype | Decision | Key Verified Controls |
| --- | --- | --- | --- |
| Web Core (P0) | `web-core-workbench.html` | **Approved** | Global target context + `PROD` alert bar, capability-gated nav, `zh-CN`/`en-US` switcher, schema read-only degradation, dual-target diff + single-target rollback, self-approval block, plugin drain |
| Web P1 Extensions | `web-p1-modules.html` | **Approved** | Dynamic plugin visibility, `RESULT_UNKNOWN` zero-replay warning, `***MASKED***` SQL result cells, break-glass `reviewNeeded` badge, live canary NGINX preview, freeze window & drift alerts |
| Web P1 Depth Governance | `web-p1-depth.html` | **Approved** | Blast-radius impact distinction (direct vs indirect), policy evaluation transparency & distinct countersign guard, silence window suppression clarity, platform vs business health separation, HPA manual-scale lock |
| Web P2-A Insights & Redis | `web-p2-delivery-redis.html` | **Approved** | Explicit retry-excluded DORA denominator, frozen cross-service train manifest, clear ARM64/AMD64 mismatch block banner, Redis read-only command + key-prefix whitelist visibility |
| Web P2-B Cloud FinOps & Platform Ops | `web-p2-cloud-ops.html` | **Approved** | Top zero-auto-delete safety guard banner, unallocated & idle/public-exposure highlight pills, SigV4 S3/MinIO inspector, one-click API consumer key revocation with SHA-256 prefix masking, non-mutating IAM policy dry-run preview |
| Web P2-OpsGov Extended Ops & Contracts | `web-p2-ops-governance.html` | **Approved** | Prominent zero-silent-destruction guard bar, active-route decommission block feedback, missed dangerous cron `pending_confirmation` badge, SHA-256 file distribution integrity, 2-step DB session kill friction, OpenAPI breaking-change & impacted-consumer alert |
| Web P3 Edge & Self-Healing Automation | `web-p3-edge-automation.html` | **Approved** | Human-in-the-loop safety banner, edge expired-command skip & busy-window defer indicators, circuit-open human-escalation badge, IaC unverified-backup apply block, multi-gateway auth-drop incompatibility preview |
| Web Full Ecosystem Completion (v0.7) | `web-p2p3-ecosystem.html` | **Approved** | Visual SLO budget bar & release-restricted badge, MQ replay impact & offset approval guard, Nacos/ArgoCD drift visibility, OS patch batch hold & CI quota isolation clarity, self-audited SHA-256 log export |
| Web UX, Onboarding & Command Palette (v0.8) | `web-ux-onboarding.html` | **Approved** | Eliminates 18-item flat sidebar clutter via 5 capability-gated groups + `⌘K` palette; resolves cold-start friction via 4-step live checklist & 1-click demo data seeder; enforces high-contrast `PROD` target banner, empty-state guidance & 100% `en-US` i18n parity |
| Web Tiered Editions & Readiness (v0.9) | `web-edition-control.html` | **Approved** | Clear Personal/Team/Enterprise comparison cards, searchable per-feature 3-state switchboard (`inherit`/`enabled`/`disabled`), hot-updatable manifest JSON import/export, strict server-side `403 CAPABILITY_DISABLED` & RBAC gating, and actionable Pre-GA security readiness scorecard |
| Web Visual RBAC & Audited Console (v0.10) | `web-rbac-console.html` | **Approved** | Clear separation of 6 standard roles + custom roles, live Casbin policy sync, instant principal/target/action permission simulator, prominent dangerous-command guardrail banner (`rm -rf /`, `mkfs`, `DROP DATABASE` blocked) & immutable console transcript |
| Web Enterprise IAM, ABAC, PAT & Settings (v1.1) | `web-enterprise-iam.html` | **Approved** | Fixes custom-role raw-string input defect via grouped visual checkbox matrix; surfaces Casbin cache epoch/hit metrics, nested group inheritance, explicit-deny ABAC rule builder, show-once SHA-256 scoped PATs with instant revoke, directory sync dry-run diff, workspace-scoped edition overrides & 10-line declarative config self-check |
| Official Website & VitePress Docs Portal | `official-site-and-docs.html` | **Superseded** | Initial dark/light portal; replaced by zero-gradient minimalist monochrome design system (`opsdock-minimalist-system.html`) |
| Minimalist Monochrome Design System (Site + Docs + Software UI) | `opsdock-minimalist-system.html` | **Approved** | Eliminates generic "AI slop" neon/cyan gradients, glows, and heavy visual noise; aligns Web App, Official Site, and Docs on pure `#ffffff` (Dimo-inspired light) & `#08090a` (Orca-inspired dark) surfaces, medium-weight `500` editorial display typography, crisp `1px` hairlines, monochrome solid primary CTAs, and an interactive full-width OpsDock application window demonstrating real operational workflows |
| CD Platform Information Architecture & Connected Overview | `web-cd-platform-ia.html` | **Approved** | Resolves fragmented sidebar & milestone-named menus by unifying terminology around standard CD concepts (`Applications & Environments`, `Artifacts & Configs`, `Deployments`, `Change Approvals`), grouping into 4 lifecycle layers (`DELIVERY / INFRA / SRE / ADMIN`), cleaning debug noise out of the top header, and adding a connected 4-stage CD pipeline overview with live Recent Deployments & Environment Status |
| Web v1.2.0 Governance Closure, Quotas, GPU Compute Ops & Live Executors | `web-v12-quota-gpu-executors.html` | **Approved** | Preserves Orca/Dimo monochrome tokens and 4-layer CD navigation without decorative bloat; mounts `quota` under `Security & System (ADMIN)` with clear separation of `QUOTA_EXCEEDED` (422/403, non-retryable) vs `429 RATE_LIMITED`; mounts `gpu.inventory` / `gpu.quota` / `gpu.telemetry` under `Infrastructure (INFRA)` with capability-gated sub-tabs, TTL preemption-protected locks, XID fault cordon indicators, and read-only FinOps idle hints (zero auto-release); surfaces unified release pre-check gates (freeze window, SLO budget, countersign quorum, HPA safety, model VRAM/CUDA preflight, blast-radius quota) and live/sandbox executor status |
| Desktop Tauri 2 | `desktop-shell.html` | **Approved** | Local Sidecar vs Remote 0-sidecar clarity, `T-DEMO-A` cross-instance epoch isolation log, owned-process-only exit guard |
| Mobile React Native | `mobile-app.html` | **Approved** | Focused on-call layout (Releases / Schema Guard / Connect), `zh-CN`/`en-US` toggle, loopback URL block, offline read-only banner, background-resume revocation lock |

## 3. Conclusion

- **Status**: **Approved**
- **Ongoing Rule**: All future UI additions or layout revisions must update the prototypes in `docs/design/prototypes/` and append a review entry here before modifying production UI code.
