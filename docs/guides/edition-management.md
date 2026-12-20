> **Language**: **English** | [简体中文](edition-management.zh-CN.md)

# OpsDock · Tiered Edition & Feature Switchboard Guide

OpsDock ships from a **single unified binary** supporting three cleanly separated editions (`personal`, `team`, `enterprise`) plus runtime per-feature switches and hot-updatable feature manifests.

## 1. Edition Tiers at a Glance

| Edition | Config Preset | Target Audience | Default Included Capabilities |
| --- | --- | --- | --- |
| **Personal** | [`configs/editions/personal.yaml`](../../configs/editions/personal.yaml) | Individual developers & single-host ops | Zero-dependency SQLite, Services/Targets, Immutable Materials, Templates, Releases & Rollback, Sandbox/Docker/Systemd/PM2 Deployers, Hosts & Controlled Jobs, Built-in CI, Edition Switchboard |
| **Team** | [`configs/editions/team.yaml`](../../configs/editions/team.yaml) | Engineering & SRE teams (PG16 multi-replica) | Everything in Personal + Multi-Stage Approvals & Feishu/DingTalk OA, Kubernetes Deployer, Prometheus/Grafana Links, Masked SQL Workbench & Tickets, Temp Grants & Break-Glass, Gateway Canary, Topology/Alerts, DORA/Trains/Redis, Extended OpsGov, **Visual RBAC & Audited Console** |
| **Enterprise** | [`configs/editions/enterprise.yaml`](../../configs/editions/enterprise.yaml) | Multi-cloud / regulated organizations | Everything in Team + Multi-Cloud FinOps/S3, Feature Flags & API Consumers, IAM Policy Dry-Run, Edge/Offline Rollouts, Auto-Remediation Circuit Breaker, IaC/DR Drills, Full Appendix A Ecosystem (SLO Error Budgets, Incidents/Traces, MQ Replay, Nacos/GitOps, OS Patching, CI Quotas, Rotation & Audited Export) |

## 2. Starting with a Tier Preset

```bash
./bin/opsdock edition show --config configs/editions/personal.yaml
./bin/opsdock start --config configs/editions/personal.yaml
# Override edition via flag or environment variable:
OPSDOCK_EDITION=team ./bin/opsdock start --config configs/editions/team.yaml
```

## 3. Runtime Switching, Per-Feature Overrides & Manifest Hot-Updates

Authorized administrators (`admin.edition.write`) can dynamically manage tiers without recompiling:

1. **Switch Edition Live**: `PUT /api/v1/edition/active` (`{"edition": "team"}`) or click a tier card in **Editions & Switches**.
2. **Per-Feature 3-State Override**: `PUT /api/v1/edition/features/{key}/override` with `inherit`, `enabled` (force ON even on Personal), or `disabled` (force OFF even on Enterprise).
3. **Hot-Update Feature Manifest JSON**: `PUT /api/v1/edition/manifest` to move features across tiers, adjust defaults, or add custom feature catalog entries—persisted in SQLite/PG16 (`edition_feature_catalog`) and enforced immediately on `/api/v1/capabilities` and server routes (`503 CAPABILITY_DISABLED`).
