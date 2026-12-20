> **Language**: **English** | [简体中文](server-deployment.zh-CN.md)

# Server Deployment, Multi-Replica Scaling & Backup/Restore Guide

## 1. Environment Variables & Security Guardrails

- Always run `configs/server.yaml` (`profile: server`). `test-identity` and `approval.sandbox` are rejected at startup in server profile.
- Database DSNs and OIDC/provider credentials must use `env:` or `file:` references (`env:OPSDOCK_DATABASE_URL`, `file:/run/secrets/...`). Plaintext secrets in YAML are rejected.

## 2. Database Migrations

```bash
export OPSDOCK_DATABASE_URL="postgres://opsdock:<secret>@pg:5432/opsdock?sslmode=require"
opsdock migrate --config configs/server.yaml
```
Migrations use PostgreSQL advisory locks for mutual exclusion across replicas.

## 3. Role-Based Horizontal Scaling

```bash
opsdock start --config configs/server.yaml --roles api --node-id api-1
opsdock start --config configs/server.yaml --roles api --node-id api-2
opsdock start --config configs/server.yaml --roles scheduler --node-id sch-1
opsdock start --config configs/server.yaml --roles worker --node-id wrk-1
```
See `deploy/multi-replica/docker-compose.yml` for a reference topology.

## 4. Backup & Recovery Mode (ARC-19)

```bash
opsdock backup --config configs/server.yaml --out /backup/opsdock.sql
opsdock restore --config configs/server.yaml --in /backup/opsdock.sql
```
After restore, OpsDock automatically enables `recovery_mode=true` to halt new job dispatches until in-flight `leased`/`unknown` jobs are audited and reconciled.
