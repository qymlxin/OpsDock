> **语言**: [English](README.md) | **简体中文**

# OpsDock · 运维坞

**One Core. Endless Possibilities.**  
一个内核，无限可能。

OpsDock 面向需要在多个环境与集群之间发布、审批和恢复服务的团队，也能在个人电脑上以最小组合（SQLite + 隔离演练）零外部依赖启动。

## 核心架构特性

- **轻内核与严格依赖边界**：`internal/kernel` 不依赖数据库驱动、HTTP 框架或业务 SDK（由 `tests/arch/boundary_test.go` 自动校验）。
- **本地与服务端同构**：同一份 Go 业务代码与同一个 `opsdock` 二进制支持本地 SQLite（`local`）和服务端 PostgreSQL 16（`server`），按 `--roles api,scheduler,worker` 独立扩容。
- **统一插件与零副作用禁用**：显式注册、DAG 依赖校验、环检测、冲突报告；禁用插件工厂调用数为零、无后台任务、无连接。
- **统一物料与冻结发布计划**：`MaterialType` / `MaterialSchema` (JSON Schema 2020-12) / `Material` / 不可变 `MaterialVersion` / `ReleaseBundle` / 确定性 `planDigest`。已通过交接包全部 12 项契约向量（`D01`–`D12`）。
- **跨端共享契约**：`api/openapi.yaml` (OpenAPI 3.1.1) 生成 `@opsdock/sdk`，由 Web（React/Vite）、桌面端（Tauri 2 + Go sidecar）、移动端（`@opsdock/mobile`）共享。
- **可选 P1 & P2 全栈业务模块**：主机与受控作业（`OPS-01..06`）、Docker/Systemd/PM2 部署器、SQL 只读脱敏工作台与工单（`DB-01..08`）、临时授权与应急破窗（`IAM-07/10`）、飞书/钉钉审批、网关金丝雀与 NGINX 预览、内置轻量 CI / 冻结窗 / 漂移检测 / 全局检索、P1 深度治理（拓扑影响面 `CAT-05` / 多级会签 `IAM-09` / 告警静默 `OBS-05` / 自监控 `PLT-05` / HPA 冲突守卫 `RUN-03`）、P2-A 交付效能与 Redis（去重分母 DORA `REL-12` / 发布列车 `REL-11` / 多架构守卫 `CI-08` / 纯 Go RESP2 Redis 治理 `DB-12`）与 P2-B 多云 FinOps 与平台运营（只读多云成本分摊与零自动删除风险扫描 `CLD-01..07` / 纯 Go SigV4 S3/MinIO 插件 `CLD-06` / 特性开关 `TPL-09` / SHA-256 API Consumers 吊销 `GW-07` / 故障 Runbook `PLT-09` / 策略零变更预演 `IAM-13`）。

## 快速开始

### 本地最小模式（M0，零外部依赖）

```bash
go build -o bin/opsdock ./cmd/opsdock
./bin/opsdock config check --config configs/m0-local.yaml
./bin/opsdock start --config configs/m0-local.yaml
```

### 本地演练模式（M1，含模板、审批、沙箱发布与回退）

```bash
./bin/opsdock start --config configs/local.yaml
```

### 服务端多副本（M2，PostgreSQL 16）

```bash
export OPSDOCK_DATABASE_URL="postgres://..."
./bin/opsdock migrate --config configs/server.yaml
./bin/opsdock start --config configs/server.yaml --roles api
./bin/opsdock start --config configs/server.yaml --roles scheduler
./bin/opsdock start --config configs/server.yaml --roles worker
```

## 文档导航

- [开发原则与工程规范（含 UI 原型先行原则）](docs/development-principles.md)
- [UI 原型设计归档库（Web P0/P1 · Desktop · Mobile）](docs/design/prototypes/README.md)
- [实施进度总表（首期 68 项 + P1 扩展）](docs/implementation-status.md)
- [验收与交付报告（含 7 问解答与基准实测）](docs/verification-report.md)
- [技术栈决策记录 ADR-0001](docs/decisions/0001-stack.md)
- [UI 原型先行决策记录 ADR-0002](docs/decisions/0002-ui-prototype-first.md)
- [本地快速启动指南](docs/guides/local-quickstart.md)
- [服务端部署、多副本与备份恢复指南](docs/guides/server-deployment.md)
- [插件开发指南](docs/guides/plugin-development.md)
- [三端构建指南](docs/guides/client-builds.md)

## 一键验证命令

```bash
./scripts/verify-m0.sh          # M0 离线端到端 CLI 验收
./scripts/benchmark-arc20.sh    # ARC-20 轻量化与多副本基准实测
./scripts/check-codegen.sh      # ARC-40 全量代码生成零差异与干净重建校验
```
