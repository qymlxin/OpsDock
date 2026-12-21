> **Language**: **English** | [简体中文](enterprise-gap-triage.zh-CN.md)

# OpsDock · Enterprise Gap Assessment & Necessity Triage (`v1.0.0` → `v1.1.0+`)

> This document candidly inventories the remaining ~22% enterprise scenarios beyond OpsDock `v1.0.0` (which already satisfies ~78/100 enterprise operations, governance, and RBAC scenarios) and classifies every gap by **engineering necessity**: **Build Now (`v1.1.0`)**, **Planned Later (`v1.2+`)**, or **Intentionally Out-of-Scope (Avoid Platform Bloat)**.

---

## 1. Executive Scorecard

| Dimension | `v1.0.0` Baseline | `v1.1.0` Target | Key Upgrade |
| --- | :---: | :---: | --- |
| **RBAC / ABAC / IAM Depth** | 78 / 100 | **95 / 100** | Epoch-cached Casbin + Nested Groups + True ABAC + Scoped PATs + Directory Sync + Role-Based SQL Masking |
| **Configuration Simplicity** | 75 / 100 | **94 / 100** | 10-line declarative `edition:` auto-expansion + `plugins.extra`/`disable` + Workspace Edition Overrides + Self-Check UI |
| **Prototype-First UX Compliance** | 92 / 100 | **100 / 100** | All 15 screens prototyped & visually verified in Chrome; Checkbox Role Matrix replaces raw text input |

---

## 2. Complete Triage of the Remaining 22 Enterprise Scenarios

### Bucket A — Must-Build Now (`v1.1.0`: High ROI, Core Enterprise Control-Plane Value)

These 9 gaps directly impact security, high-concurrency performance, real multi-team adoption, and configuration ergonomics without bloating the product scope:

| # | Scenario / Gap | Why It Matters | `v1.1.0` Engineering Solution |
| :---: | --- | --- | --- |
| **1** | **Casbin Per-Request DB Reload Bottleneck** | `authz.Engine.Authorize()` previously loaded all workspace policy rules from DB and rebuilt a `casbin.Enforcer` on every API request — high latency under concurrency or 10k+ rules. | **Per-Workspace Epoch-Cached Enforcer** (`sync.RWMutex` + monotonic revision + 5s cross-replica safety TTL) with instant `InvalidateWorkspace()` on any policy/binding/ABAC/group write. |
| **2** | **No User & Nested Group Directory** | Binding policies directly to raw user strings fails when teams reorganize (`alice` → `payment-team` → `eng-dept`). | Dual-DB Goose v9 `iam_users`, `iam_groups`, `iam_group_members` with cycle-safe recursive group expansion during `Authorize()`. |
| **3** | **Missing True ABAC (Attribute-Based Access Control)** | Large orgs need rules by resource attribute (*"allow `release.submit` on `env=staging`, DENY on `env=prod` or `tier=P0`"*), not brittle per-target ID lists. | `iam_abac_rules` evaluated live inside `Authorize()` against target attributes (`environment`, `isProduction`, `tier`, `owner`); **explicit `deny` always wins**. |
| **4** | **No Scoped Service Accounts / Personal Access Tokens (PAT)** | CI/CD pipelines and automation bots need least-privilege tokens (`opd_pat_...`) bound to specific actions & targets with expiry & instant revocation — never full admin sessions. | `iam_tokens` (SHA-256 hashed, plaintext shown **once**), live verification in `identity.Service.Authenticate()`, and mandatory token-scope intersection in `authz.Engine.Authorize()`. |
| **5** | **No Enterprise Directory Sync (LDAP / AD / SAML / Feishu / DingTalk)** | Enterprises manage org groups centrally and want automatic group→role mapping without manual duplicate entry. | `POST /api/v1/iam/directory-sync/{preview,apply}` supporting dry-run diff + idempotent group/user/role synchronization for LDAP, SAML 2.0, Feishu, and DingTalk mappings. |
| **6** | **Static SQL Column Masking for All Roles** | Security auditors or DBA break-glass roles sometimes need scoped unmasking on specific columns while developers stay masked. | `iam_field_mask_policies` mapping `(role, tablePattern, columnPattern) → mask | unmask`, audited on every policy change. |
| **7** | **Global-Only Edition Toggle** | Multi-tenant enterprises need workspace-level edition controls (e.g., `enterprise` for production org, `team` for internal sandbox). | `workspace_edition_overrides` table + `GET/PUT /api/v1/edition/workspaces/{ws}` with quota & feature override support. |
| **8** | **Verbose 34-Plugin YAML Boilerplate** | `configs/editions/enterprise.yaml` required manually listing 34 plugin IDs — intimidating and error-prone for operators. | Declarative **`edition: personal \| team \| enterprise`** auto-expands canonical plugins when `plugins.enabled` is omitted, plus concise **`plugins.extra`** and **`plugins.disable`** diffs (~10-line YAML!). |
| **9** | **Raw Text Role Editing & Scattered Settings** | Editing custom roles via comma-separated action strings causes typos; operators also need a unified connectivity/system self-check view. | **Grouped Visual Checkbox Permission Matrix** + 6-tab Enterprise IAM Console + **Unified System Settings & Self-Check** card. |

---

### Bucket B — Valuable Later (`v1.2.0` – `v1.3.0`: High Value, Separate Architecture Milestone)

These 4 scenarios are legitimate OpsDock domain enhancements, scheduled cleanly for dedicated future minor releases so `v1.1.0` stays laser-focused and rock-solid:

| # | Scenario | Target | Rationale for Deferring |
| :---: | --- | :---: | --- |
| **10** | **Interactive WebSocket PTY Terminal (SSH / K8s Exec + Asciinema Replay)** | `v1.2.0` | Current Audited Console covers safe command guardrails + immutable transcript; real PTY streaming needs WebSocket backpressure, resize frames, and binary session recording storage. |
| **11** | **Out-of-Process gRPC Plugin Runtime** | `v1.2.0` | Current compiled-in `kernel.Plugin` contracts cover 34 plugins cleanly; gRPC/process isolation is needed once third-party polyglot (Rust/Python/closed-source) plugins arrive. |
| **12** | **Guardrailed AI Ops Copilot** | `v1.3.0` | Read-only incident summarization & draft release plans with zero autonomous production mutation — requires LLM provider abstraction and PII redaction pipeline. |
| **13** | **Multi-Control-Plane Active-Active Federation** | `v1.3.0` | Single control plane + multi-replica PG16 already scales to thousands of targets; global geo-federation adds CRDT/consensus complexity only needed by hyperscalers. |

---

### Bucket C — Intentionally Out-of-Scope (Platform Bloat — Integrate, Never Reinvent!)

These 9 platform-scale scenarios are **explicitly rejected from OpsDock core** to protect product clarity, maintainability, and zero-bloat operations. OpsDock integrates with dedicated best-of-breed tools instead:

| # | Rejected Platform Scope | Why It Is Unnecessary Bloat | Sanctioned OpsDock Integration |
| :---: | --- | --- | --- |
| **14** | **Full Standalone Enterprise IdP / HRIS** | Competing with Okta, Keycloak, Azure AD, or LDAP directories introduces massive auth surface area. | Use OIDC/JWT + `v1.1.0` Directory Sync (`LDAP/SAML/Feishu/DingTalk`). |
| **15** | **SaaS Billing, Invoicing & Payment Gateways** | OpsDock is self-hosted operational infrastructure, not a commercial ERP/billing suite. | Use Edition Manifest + Workspace Overrides (`v1.1.0`). |
| **16** | **Distributed Log / Trace / Metrics TSDB Storage** | Reinventing Prometheus, Loki, ClickHouse, or Tempo bloats storage and ops cost. | Use `observe.links`, Alertmanager integration, and SLO health gates. |
| **17** | **Full Git Hosting & Enterprise CI Build Farm** | Reinventing GitLab/GitHub Actions/Tekton duplicates mature SCM ecosystems. | Keep `ci.builtin` lightweight; ingest OCI artifacts & digests from external CI. |
| **18** | **Bare-Metal IPMI/PXE Provisioning & Hardware CMDB** | Datacenter physical lifecycle belongs to NetBox/MAAS/Ironic. | Sync host inventory metadata into OpsDock `ops` & `catalog`. |
| **19** | **Full Enterprise ITSM / Helpdesk Ticketing** | Competing with Jira Service Management or ServiceNow creates duplicate workflows. | Bind approval digests via `approvals` & OA connectors (DingTalk/Feishu/Webhook). |
| **20** | **Full Container Registry / Artifact Binary Mirror** | Harbor/ECR/GHCR already handle OCI layer deduplication and vulnerability scanning. | Pin immutable `sha256:` digests in `artifact.oci`. |
| **21** | **Full WAF / DDoS / L4 Network Load Balancer** | Data-plane packet filtering belongs to Cloudflare, Envoy, NGINX, or F5. | Manage declarative routes & canary weights via `gateway`. |
| **22** | **Full Enterprise SIEM / SOAR Threat Hunting** | Long-term security analytics belongs to Splunk, Sentinel, or Wazuh. | Stream immutable OpsDock audit logs via SHA-256 verified export (`ecosystem`). |

---

## 3. Prototype Audit & Rationality Findings

Every existing UI screen across Web, Desktop, Mobile, and Official Docs was audited against `docs/design/prototypes/`:

1. **Coverage**: All 14 existing screens (`v0.1`–`v1.0.0`) already had HTML prototypes and Chrome PNG previews.
2. **Fixes Applied in This Audit**:
   - **Archive Preview Gallery**: Updated `docs/design/prototypes/README.md` & `README.zh-CN.md` to showcase all visual previews (previously only 4 of 14 were embedded).
   - **Bilingual Review Parity**: Updated `docs/design/prototypes/rationality-review.zh-CN.md` to include the complete sign-off matrix for `v0.2`–`v1.1.0` matching English 1:1.
   - **UX Rationality Fixes (`v1.1.0` Prototype `web-enterprise-iam.html`)**: Replaced manual comma-separated role action editing with a **Grouped Checkbox Permission Matrix**, added dedicated sub-tabs for **Users/Groups**, **ABAC Builder**, **Scoped PATs**, **Directory Sync / Masking**, and **Audited Console**, and added **Workspace Edition Overrides + Unified System Self-Check** to the Edition & Settings view.
