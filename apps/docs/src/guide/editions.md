# Tiered Editions & Dynamic Feature Switchboard

OpsDock ships from a **single unified binary** supporting three cleanly separated editions—**Personal**, **Team**, and **Enterprise**—backed by a persisted, runtime-editable feature switchboard (`internal/modules/edition`, Goose v7).

## Edition Matrix

| Tier | Preset File | Recommended DB & Mode | Included Capabilities |
| --- | --- | --- | --- |
| **Personal** | `configs/editions/personal.yaml` | SQLite WAL (`local`) | 11 core capabilities: Services & Targets, Immutable Materials, Templates, Releases & Rollback, Sandbox / Docker / Systemd / PM2 Deployers, Hosts & Controlled Jobs, Built-in CI & Search, Edition Switchboard |
| **Team** | `configs/editions/team.yaml` | PostgreSQL 16 (`server`) | Everything in Personal + 10 collaborative modules: Multi-Stage Approvals & Feishu/DingTalk OA, Kubernetes Deployer, Prometheus/Grafana Links, Masked SQL Workbench & Tickets, Temp Grants & Break-Glass, Gateway Canary, Topology & Alerts, DORA / Trains / Redis, Extended OpsGov, **Visual RBAC & Audited Console** |
| **Enterprise** | `configs/editions/enterprise.yaml` | PostgreSQL 16 HA (`server`) | Everything in Team + 3 enterprise governance suites: Multi-Cloud FinOps & SigV4 S3, Edge Offline & Self-Healing / IaC / DR, Full Appendix A Ecosystem (SLO Budgets, Incidents/Traces, MQ Replay, Nacos/GitOps, OS Patching, CI Quotas, Rotation & Audited Export) |

## Starting with a Specific Edition (10-Line Declarative YAML in `v1.1.0`)

Setting `edition: personal | team | enterprise` automatically expands the canonical plugin set (and automatically omits `approval.sandbox` in `profile: server`). Use `plugins.extra` / `plugins.disable` for concise overrides:

```yaml
schemaVersion: 1
profile: server
edition: enterprise      # Auto-expands canonical enterprise plugins
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_PG_DSN"
identity:
  provider: oidc
plugins:
  disable: ["deploy.pm2"] # Optional concise opt-out
```

```bash
# Inspect effective feature count for any preset
./opsdock edition show --config configs/editions/personal.yaml

# Override edition via CLI flag or environment variable
OPSDOCK_EDITION=team ./opsdock start --config configs/editions/team.yaml
```

> **Multi-Tenant Workspace Overrides (`v1.1.0`)**: Override the active edition and target/user quotas per workspace via `PUT /api/v1/edition/workspaces/{ws}` and inspect live declarative expansion & Casbin cache health via `GET /api/v1/system/settings/check`.

## Runtime Switching, Per-Feature Overrides & Manifest Hot-Updates

Authorized admins (`admin.edition.write`) can adjust capabilities **live without restarting or recompiling**:

1. **Live Tier Switch (`PUT /api/v1/edition/active`)**: Switching `Enterprise → Personal` immediately removes Enterprise/Team tabs from `/api/v1/capabilities` and returns `503 CAPABILITY_DISABLED` on gated backend routes.
2. **Per-Feature 3-State Override (`PUT /api/v1/edition/features/{key}/override`)**:
   - `inherit`: follow the active edition's minimum tier.
   - `enabled`: force a feature **ON** (e.g., unlock `db.workbench` on a Personal instance).
   - `disabled`: force a feature **OFF** (e.g., minimize attack surface on an Enterprise instance).
3. **Hot-Update Feature Manifest JSON (`PUT /api/v1/edition/manifest`)**: Re-assign any feature's `minEdition`, `defaultEnabled`, or bilingual titles at runtime; persisted in SQLite and PostgreSQL 16 across restarts.

::: tip Production Readiness Scorecard
Every edition includes `GET /api/v1/system/readiness-report`, scoring storage health, recovery mode, authentication posture, security headers/rate limiting, and plugin health out of 100 directly in **Editions & Switches**.
:::
