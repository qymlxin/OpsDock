# Visual RBAC Matrix & Controlled Audited Console

Introduced in `v0.10.0` (enabled by default in **Team** and **Enterprise** editions, and toggleable in **Personal** via the Edition Switchboard), the `rbacconsole` plugin brings live Casbin policy management and guarded command execution into one unified interface.

## 1. Visual RBAC Role Matrix (Live Casbin Sync)

OpsDock seeds 6 least-privilege roles per workspace and supports custom role definitions (`POST /api/v1/rbac/roles`):

| Built-in Role | Intended Persona | Core Permissions |
| --- | --- | --- |
| `owner` | Workspace Administrator | `*` (full workspace authority) |
| `release_manager` | Delivery Lead | `catalog.*`, `target.*`, `material.*`, `template.*`, `release.*` |
| `approver` | Change Reviewer | `approval.read`, `approval.decide`, `release.read` |
| `operator` | On-Call SRE | `ops.*`, `db.query`, `console.exec`, `release.rollback`, `governance.topology` |
| `auditor` | Security & Compliance | `audit.read`, `release.read`, `approval.read`, `ecosystem.read`, `rbac.read` |
| `viewer` | Read-Only Stakeholder | `catalog.read`, `target.read`, `material.read`, `release.read` |

### Instant Casbin Policy Synchronization

- Creating a binding (`POST /api/v1/rbac/bindings`) scoped to a `subject`, `roleId`, `projectId`, and `targetId` immediately writes corresponding rules into Casbin's `policy_rules` table across all replicas.
- Revoking a binding (`DELETE /api/v1/rbac/bindings/{id}`) immediately removes the synced policies.
- Use the **Live Effective Permission Simulator** (`POST /api/v1/rbac/check`) to verify whether any `(subject, targetId, action)` evaluates to `ALLOW` or `DENY` before granting access.

## 2. Controlled Audited Operations Console

Every interactive session (`POST /api/v1/console/sessions`) is bound to an explicit `targetId`, authorized via `console.exec`, and recorded immutably in `console_transcripts`:

::: danger Built-in Destructive Command Guardrail
Before executing any command (`POST /api/v1/console/sessions/{id}/exec`), OpsDock checks a built-in safety ruleset blocking destructive patterns including `rm -rf /`, `mkfs`, `dd if=`, `shutdown`, `reboot`, `chmod -R 777 /`, `:(){`, `DROP DATABASE`, `DROP TABLE`, `TRUNCATE TABLE`, and unverified piped shell execution (`| sh`, `| bash`). Blocked attempts return `BLOCKED_DANGEROUS_COMMAND` and are permanently logged to both the session transcript and the workspace audit trail.
:::

## 3. Enterprise IAM, Epoch-Cached Casbin, ABAC & Scoped PATs (`v1.1.0`)

`v1.1.0` upgrades OpsDock's authorization layer (Goose v9 dual-DB) to full enterprise scale:

- **Epoch-Cached Casbin Engine**: Per-workspace cached `*casbin.Enforcer` keyed by monotonic epoch + atomic store revision (0ms invalidation on local policy/group/ABAC changes, 5s cross-replica safety TTL), with live cache hit telemetry in `/api/v1/system/settings/check`.
- **Grouped Visual Checkbox Role Matrix**: Create and update custom roles using grouped permission checkboxes (`GET /api/v1/rbac/action-catalog`), automatically re-syncing all bindings referencing the role.
- **Hierarchical Users & Nested Groups**: Organize principals (`POST /api/v1/iam/users`, `/api/v1/iam/groups`, `/api/v1/iam/groups/{id}/members`) with cycle-safe recursive ancestor expansion (`alice → pay-team → eng-dept`).
- **True ABAC Attribute Rules**: Define attribute rules (`POST /api/v1/iam/abac-rules`) matching target metadata (`environment`, `isProduction`, `tier`, `owner`). **Explicit `deny` always overrides inherited `allow`.**
- **Scoped Service Accounts & PATs**: Mint least-privilege `opd_pat_...` tokens (`POST /api/v1/iam/tokens`) with explicit `allowedActions`, `targetScope`, and TTL. Plaintext is shown **once**; only SHA-256 hashes are persisted, and revocation (`POST /api/v1/iam/tokens/{id}/revoke`) takes effect immediately (`401`).
- **Directory Sync & Role-Based SQL Masking**: Dry-run and apply LDAP / SAML 2.0 / Feishu / DingTalk group→role mappings (`POST /api/v1/iam/directory-sync/{preview,apply}`) and per-role SQL column masking policies (`/api/v1/iam/mask-policies`).
