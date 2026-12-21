> **Language**: **English** | [简体中文](README.zh-CN.md)

# OpsDock · UI Prototype Archive

> This directory archives interactive, zero-dependency HTML prototypes, headless Chrome visual previews, and rationality review records across all OpsDock clients (Web P0/P1, Desktop Tauri 2, and Mobile React Native).  
> Under [`docs/development-principles.md`](../development-principles.md) and [`ADR-0002`](../decisions/0002-ui-prototype-first.md), **every new or redesigned UI screen must be prototyped and reviewed here before production coding begins.**

## Prototype Catalog

| File | Scope | Key Verifications | Production Code |
| --- | --- | --- | --- |
| [`web-core-workbench.html`](web-core-workbench.html) | Web Core Workbench (P0 / M3) | Local pairing & OIDC login, global target context + `PROD` alert banner, bilingual `zh-CN`/`en-US` toggle, light/dark themes, capability-gated nav simulation, JSON Schema unknown-widget read-only degradation, dual-target diff & single-target rollback, self-approval block, masked audit, plugin drain | `apps/web/src/App.tsx`, `packages/ui/` |
| [`web-p1-modules.html`](web-p1-modules.html) | Web P1 Extension Modules | Live plugin capability checkboxes hiding disabled tabs, hosts & batch jobs (`RESULT_UNKNOWN` zero auto-replay banner), read-only masked SQL workbench (`***MASKED***`), temp grants & break-glass, canary weight slider + live NGINX preview, freeze windows / drift / authz-filtered search | `apps/web/src/LazyP1Panels.tsx` |
| [`web-p1-depth.html`](web-p1-depth.html) | Web P1 Depth Governance (v0.2) | Resource dependency & blast-radius impact graph (`CAT-05`), multi-stage countersign approval policies (`IAM-09`), Alertmanager dedup & maintenance silences (`OBS-05`), platform self-monitoring & HPA conflict guard (`PLT-05` / `RUN-03`) | `apps/web/src/LazyGovernancePanels.tsx` |
| [`web-p2-delivery-redis.html`](web-p2-delivery-redis.html) | Web P2-A Delivery Insights & Redis (v0.2) | DORA release quality metrics with retry-dedup denominator (`REL-12`), cross-service frozen release trains (`REL-11`), multi-arch ARM64/AMD64 guard (`CI-08`), Redis command/key-prefix governance (`DB-12`) | `apps/web/src/LazyP2InsightsPanel.tsx` |
| [`web-p2-cloud-ops.html`](web-p2-cloud-ops.html) | Web P2-B Cloud FinOps, S3/MinIO & Platform Ops (v0.3) | Read-only multi-cloud cost allocation & unallocated/idle/public-exposure scanner (`CLD-01..07`, zero auto-delete), SigV4 S3/MinIO object governance (`CLD-06`), feature flags (`TPL-09`), SHA-256 API consumers & revocation (`GW-07`), runbooks (`PLT-09`) & IAM policy dry-run (`IAM-13`) | `apps/web/src/LazyCloudOpsPanel.tsx` |
| [`web-p2-ops-governance.html`](web-p2-ops-governance.html) | Web P2-OpsGov Extended Operations & Contracts (v0.4) | Service lifecycle decommission traffic guard (`CAT-07`), ephemeral PR envs (`CAT-08`), controlled cron jobs with missed-run confirmation (`OPS-07`), SHA-256 file distribution with path guard (`OPS-08`), DB live diagnostics & 2-step session kill (`DB-09`), OpenAPI breaking-change guard & 3rd-party API tracking (`GW-06/08`), Helm/K8s node drain PDB guard (`RUN-09/12`) | `apps/web/src/LazyOpsGovPanel.tsx` |
| [`web-p3-edge-automation.html`](web-p3-edge-automation.html) | Web P3 Edge, Self-Healing & Enterprise Resilience (v0.5) | Edge & offline node rollout with expired-command skip & busy-window reboot defer (`RUN-13`/`PLT-11`), Runbook auto-remediation circuit breaker to human escalation (`PLT-10`), IaC plan digest approval & destroy backup gate (`CLD-08`), cross-region DR drills (`CLD-09`), multi-gateway migration zero-silent-auth-drop guard (`GW-09`) | `apps/web/src/LazyP3EdgeAutoPanel.tsx` |
| [`web-p2p3-ecosystem.html`](web-p2p3-ecosystem.html) | Web Full Ecosystem Completion (v0.7) | 100% Appendix A closure: SLO error budget release restriction (`OBS-09`), incidents & traces (`OBS-07/08`), Kafka/RabbitMQ controlled replay (`DB-14`), DB restore drills/dialects/RLS (`DB-10/11/13`), Nacos/Apollo drift (`TPL-08`), CRD/ArgoCD GitOps (`RUN-10/11`), Caddy/Kong/traffic policies (`GW-04/05`), OS patching (`OPS-09`), CI runner quotas (`CI-09`), credential rotation & audited log export (`IAM-08/12`) | `apps/web/src/LazyEcosystemPanel.tsx` |
| [`web-ux-onboarding.html`](web-ux-onboarding.html) | Web UX, Onboarding & Command Palette (v0.8) | 5-group capability-gated sidebar, `⌘K`/`Ctrl+K` quick-jump command palette, 4-step interactive onboarding checklist + 1-click demo data seeder, high-contrast `PROD` target warning bar, collapsible capabilities drawer, `<EmptyState />` guidance, mode-tabbed login & zero `en-US` i18n leaks | `apps/web/src/App.tsx`, `apps/web/src/components/` |
| [`web-edition-control.html`](web-edition-control.html) | Web Tiered Editions & Pre-GA Readiness (v0.9) | `Personal` / `Team` / `Enterprise` live edition selector, dynamic feature manifest switchboard (`inherit`/`enabled`/`disabled`), JSON manifest hot-update import/export, RBAC + server 403 gating & production readiness scorecard | `apps/web/src/LazyEditionPanel.tsx` |
| [`web-rbac-console.html`](web-rbac-console.html) | Web Visual RBAC Matrix & Audited Console (v0.10) | Visual role catalog & principal-role bindings synced live with Casbin, effective-permission simulator, controlled operations console with dangerous-command blocker & immutable transcript audit | `apps/web/src/LazyRbacConsolePanel.tsx` |
| [`web-enterprise-iam.html`](web-enterprise-iam.html) | Web Enterprise IAM, ABAC, Scoped PAT & Simplified Settings (v1.1) | Grouped visual checkbox role permission matrix (replaces manual action strings), hierarchical users & nested groups, ABAC attribute policy builder (`env=prod` deny overrides allow), scoped PATs (`opd_pat_...` shown once, SHA-256 hashed), LDAP/SAML/Feishu/DingTalk directory sync dry-run, role-based SQL masking, workspace edition overrides & 10-line declarative config self-check | `apps/web/src/LazyRbacConsolePanel.tsx`, `apps/web/src/LazyEditionPanel.tsx` |
| [`official-site-and-docs.html`](official-site-and-docs.html) | Official Enterprise Website & VitePress Docs Portal | Initial dark/light official homepage prototype | `apps/docs/` |
| [`opsdock-minimalist-system.html`](opsdock-minimalist-system.html) | Minimalist Monochrome Design System (Site + Docs + App UI) | Orca/Dimo-inspired zero-gradient high-contrast monochrome system: centered medium-weight editorial hero, interactive 6-tab OpsDock window, pure white `#ffffff` / obsidian `#08090a` dual themes, crisp `1px` hairlines & surgical semantic status indicators | `packages/ui/src/styles.css`, `apps/web/`, `apps/docs/` |
| [`web-cd-platform-ia.html`](web-cd-platform-ia.html) | CD Platform Information Architecture & Connected Overview | Replaces ERP/milestone jargon with standard CD terminology (`Applications & Environments`, `Artifacts & Configs`, `Deployments`, `Change Approvals`), 4-layer CD sidebar (`DELIVERY / INFRA / SRE / ADMIN`), clean breadcrumb header (removes debug strings), and connected 4-stage CD pipeline overview command center | `packages/client-core/src/i18n.ts`, `apps/web/src/App.tsx`, `apps/web/src/Lazy*.tsx` |
| [`web-v12-quota-gpu-executors.html`](web-v12-quota-gpu-executors.html) | Web v1.2.0 Governance Closure, Resource Quotas, GPU Compute Ops & Live Executors | Orca/Dimo monochrome light/dark & `zh-CN`/`en-US` prototype: capability-gated `quota` under Security & System (`QUOTA_EXCEEDED` vs `429 RATE_LIMITED`), `gpu.inventory` / `gpu.quota` / `gpu.telemetry` under Infrastructure (multi-source collectors, TTL leases with preemption lock, XID fault cordon & read-only FinOps hints), 6-stage release governance pre-check chain, and live/sandbox executor dashboard | `apps/web/src/LazyQuotaPanel.tsx`, `apps/web/src/LazyGpuComputePanel.tsx`, `apps/web/src/App.tsx` |
| [`desktop-shell.html`](desktop-shell.html) | Desktop Tauri 2 Shell (M4) | Local Sidecar vs Remote multi-instance switcher, same-ID target (`T-DEMO-A`) epoch isolation simulator, single-instance lock badge, owned-sidecar-only exit confirmation | `apps/desktop/src-tauri/` |
| [`mobile-app.html`](mobile-app.html) | Mobile React Native App (M5) | Phone viewport prototype: bilingual toggle, phone loopback URL guard, offline read-only lock (zero auto-submit), background-resume auth revocation lock screen, unknown schema widget degradation | `apps/mobile/src/App.tsx` |
| [`rationality-review.md`](rationality-review.md) | Full-Client Rationality Review | Information hierarchy, high-risk friction, capability gating, bilingual i18n, degradation & offline safety sign-off | All clients |

## Local Preview

Open any prototype directly in a browser (zero build step, zero external CDN dependencies):

```bash
open docs/design/prototypes/web-core-workbench.html
open docs/design/prototypes/web-p1-modules.html
open docs/design/prototypes/desktop-shell.html
open docs/design/prototypes/mobile-app.html
```

## Headless Chrome Visual Previews

### Web Core Workbench (P0)
![Web Core Workbench Prototype](previews/web-core-workbench.png)

### Web P1 Extension Modules & Depth Governance
![Web P1 Modules Prototype](previews/web-p1-modules.png)
![Web P1 Depth Governance Prototype](previews/web-p1-depth.png)

### Web P2–P3 Delivery, Cloud Ops, Ops Governance & Full Ecosystem
![Web P2 Delivery & Redis Prototype](previews/web-p2-delivery-redis.png)
![Web P2 Cloud Ops Prototype](previews/web-p2-cloud-ops.png)
![Web P2 Ops Governance Prototype](previews/web-p2-ops-governance.png)
![Web P3 Edge & Automation Prototype](previews/web-p3-edge-automation.png)
![Web P2-P3 Full Ecosystem Prototype](previews/web-p2p3-ecosystem.png)

### Web UX Onboarding, Tiered Editions, RBAC Console & v1.1 Enterprise IAM
![Web UX & Onboarding Prototype](previews/web-ux-onboarding.png)
![Web Edition Control Prototype](previews/web-edition-control.png)
![Web RBAC & Console Prototype](previews/web-rbac-console.png)
![Web v1.1 Enterprise IAM & ABAC Prototype](previews/web-enterprise-iam.png)

### Official Website, Minimalist Monochrome Design System & CD Platform IA
![CD Platform IA & Connected Overview](previews/web-cd-platform-ia.png)
![Minimalist Design System Light](previews/opsdock-minimalist-system.png)
![Minimalist Design System Dark](previews/opsdock-minimalist-system-dark.png)
![Official Website & Docs Prototype](previews/official-site-and-docs.png)

### Desktop Tauri 2 Shell
![Desktop Shell Prototype](previews/desktop-shell.png)

### Mobile React Native App
![Mobile App Prototype](previews/mobile-app.png)
