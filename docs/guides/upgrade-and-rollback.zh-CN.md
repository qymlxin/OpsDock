> **语言**: [English](upgrade-and-rollback.md) | **简体中文**

# OpsDock · 原地升级、备份与回滚运维手册

## 一、`v1.x` 升级兼容性承诺
- **三级补丁版（`v1.0.Z`）**：零数据库迁移、零新增必填配置，可直接替换二进制或容器镜像实现零风险升级。
- **二级特性版（`v1.Y.0`）**：仅包含向后兼容的增量 Goose 迁移；同大版本下旧客户端继续平稳运行。
- **一级大版本（`v2.0.0`）**：升级前须先核对对应大版本迁移说明。

## 二、升级前强制备份
```bash
# SQLite（本机 / 个人版）
./bin/opsdock backup --config configs/editions/personal.yaml --out /backups/opsdock-pre-upgrade.sqlite

# PostgreSQL 16（服务端 / 团队版 / 企业版）
./bin/opsdock backup --config configs/server.yaml --out /backups/opsdock-pre-upgrade.sql
```

## 三、PostgreSQL 16 多副本滚动升级步骤
1. 先执行一次 `opsdock migrate --config configs/server.yaml`（内置 PG Advisory Lock 防并发冲突）。
2. 按 `worker → scheduler → api` 顺序滚动更新副本。
3. 核验 `/health/ready` 返回 `recoveryMode: false` 且 `/api/v1/system/readiness-report` 评分卡为 `ready`。

## 四、灾备恢复与 `recovery_mode` 安全闸门
使用 `opsdock restore` 恢复备份后，系统会自动进入 `recovery_mode = true` 暂停自动派发，避免外部在途发布被二次重复执行（`ARC-19`），待人工对账确认后再恢复正常调度。
