> **语言**: [English](server-deployment.md) | **简体中文**

# 服务端部署、多副本与备份恢复指南

## 1. 环境变量与安全边界

- 必须使用 `configs/server.yaml`（`profile: server`）。禁止 `test-identity` 与 `approval.sandbox`。
- 数据库连接与 OIDC 凭据仅允许引用（`env:OPSDOCK_DATABASE_URL`、`file:/path`），禁止明文写入 YAML。

## 2. 数据库迁移

```bash
export OPSDOCK_DATABASE_URL="postgres://opsdock:<secret>@pg:5432/opsdock?sslmode=require"
opsdock migrate --config configs/server.yaml
```
迁移使用 PostgreSQL advisory lock 互斥执行。

## 3. 多副本扩容

```bash
opsdock start --config configs/server.yaml --roles api --node-id api-1
opsdock start --config configs/server.yaml --roles api --node-id api-2
opsdock start --config configs/server.yaml --roles scheduler --node-id sch-1
opsdock start --config configs/server.yaml --roles worker --node-id wrk-1
```
参考 `deploy/multi-replica/docker-compose.yml`。

## 4. 备份与恢复（ARC-19）

```bash
opsdock backup --config configs/server.yaml --out /backup/opsdock.sql
opsdock restore --config configs/server.yaml --in /backup/opsdock.sql
```
恢复后系统自动进入 `recovery_mode=true`，暂停新任务派发；请核查 `leased`/`unknown` 在途任务后再恢复派发。
