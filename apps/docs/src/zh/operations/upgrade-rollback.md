# 原地升级、备份与回滚手册

## SemVer 2.0.0 升级兼容承诺（`v1.x`）

- **三级补丁版（`v1.0.Z`）**：零数据库结构迁移、零新增必填配置，可直接替换二进制或容器镜像实现零风险升级。
- **二级特性版（`v1.Y.0`）**：仅包含向后兼容的增量 Goose 迁移；同大版本下旧 Web / 桌面 / 移动客户端可继续稳定运行。
- **一级大版本（`v2.0.0`）**：升级前请阅读对应大版本迁移指南。

## 一、升级前强制在线备份

```bash
# 本地 SQLite（个人版）
./opsdock backup --config configs/editions/personal.yaml --out /backups/opsdock-pre-upgrade.sqlite

# 多副本 PostgreSQL 16（团队版 / 企业版）
./opsdock backup --config configs/server.yaml --out /backups/opsdock-pre-upgrade.sql
```

## 二、多副本滚动升级顺序

1. 先运行一次 `./opsdock migrate --config configs/server.yaml`（PG Advisory Lock 并发安全）。
2. 按 `worker → scheduler → api` 顺序滚动更新副本。
3. 验证 `/health/ready` 返回 `{"status":"ready","recoveryMode":false}` 且 `/api/v1/system/readiness-report` 为 `ready`。

## 三、备份恢复与 `recovery_mode` 安全闸门（`ARC-19`）

```bash
./opsdock restore --config configs/server.yaml --in /backups/opsdock-pre-upgrade.sql
```

::: warning 自动进入 `recovery_mode = true`
执行备份恢复后系统会自动置位 `recovery_mode = true`，暂停所有自动任务派发，避免宕机前外部在途变更被二次重复执行。请在核对现场并完成 `reconcile` 对账后再解除恢复模式。
:::
