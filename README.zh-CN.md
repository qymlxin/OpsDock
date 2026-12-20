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
- **可选 P1 / P2 / P3 全生命周期业务模块**：
  - **P1 核心与深度治理**：主机与受控作业、Docker/Systemd/PM2 部署器、SQL 只读脱敏工作台与工单、临时授权与应急破窗、飞书/钉钉审批、网关金丝雀与 NGINX 预览、内置轻量 CI/冻结窗/漂移检测/全局检索，以及拓扑影响面（`CAT-05`）/多级会签（`IAM-09`）/告警静默（`OBS-05`）/平台自监控（`PLT-05`）/HPA 守卫（`RUN-03`）。
  - **P2 完整运营与治理（`v0.2.0` – `v0.4.0`）**：去重分母 DORA、跨服务发布列车、多架构守卫、纯 Go RESP2 Redis 治理、默认只读多云 FinOps 与零自动删除风险扫描、纯 Go SigV4 S3/MinIO 插件、特性开关、SHA-256 API Consumers 吊销、故障 Runbook、策略零变更预演、服务下线活跃流量阻断（`CAT-07`）、临时 PR 环境（`CAT-08`）、高危定时任务待确认与 SHA-256 文件分发（`OPS-07/08`）、DB 实时会话诊断与二次确认终止（`DB-09`）、API 破坏性变更检测与第三方 API 管理（`GW-06/08`）、Helm 差异与 K8s 节点维护 PDB 守卫（`RUN-09/12`）。
  - **P3 边缘节点、受控自愈与容灾（`v0.5.0`）**：边缘离线节点过期命令跳过与繁忙窗暂缓重启（`RUN-13`/`PLT-11`）、Runbook 自愈冷却期与超限熔断转人工（`PLT-10`）、IaC 摘要审批与销毁备份门禁（`CLD-08`）、跨区容灾演练（`CLD-09`）、多网关迁移零静默丢弃鉴权检查（`GW-09`）。
  - **附录 A 100% 全生态闭环（`v0.7.0`）**：SLO 错误预算与限制发布（`OBS-09`）、事件复盘与脱敏链路（`OBS-07/08`）、Kafka/RabbitMQ 死信受控重放（`DB-14`）、DB 恢复演练/多方言矩阵/多租户 RLS（`DB-10/11/13`）、Nacos/Apollo 漂移（`TPL-08`）、K8s CRD 与 ArgoCD GitOps（`RUN-10/11`）、Caddy/Kong 流量策略（`GW-04/05`）、补丁分批（`OPS-09`）、CI 配额池（`CI-09`）、凭据轮换（`IAM-08`）及带痕 SHA-256 审计导出（`IAM-12`）。
- **用户体验、新手引导与命令面板（`v0.8.0`）**：五大分组能力门控侧边栏、`⌘K`/`Ctrl+K` 全局命令面板、工作台四步新手引导与一键填充演示数据、选中生产目标自动亮起高对比 `PROD` 守卫横幅、可折叠授权能力抽屉、统一空状态引导卡、模式分签登录页及中英双语零残留。
- **个人 / 团队 / 企业分级版本、动态功能开关与可视化 RBAC 审计控制台（`v0.9.0` – `v1.0.0` GA）**：单一二进制支持 `configs/editions/{personal,team,enterprise}.yaml` 三级预设，支持运行期热切换分级、单功能三态覆写（`inherit`/`enabled`/`disabled`）、功能清单 JSON 热更新、接口限流与安全响应头、生产就绪度评分卡、实时同步 Casbin 的可视化 RBAC 角色矩阵，以及带高危命令阻断的留痕运维终端。
- **生产容器、Helm 与全平台桌面发布（`v1.0.0` 正式版）**：多架构 `Dockerfile`（`linux/amd64` + `linux/arm64` 推送 GHCR）、`deploy/docker-compose.prod.yml`、Kubernetes Helm Chart（`deploy/helm/opsdock/`），以及覆盖 **macOS（`.app`）、Linux（`.deb`）、Windows（`NSIS .exe`）** 的全平台 Tauri 2 桌面安装包发布流水线。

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

## 企业级官网与在线文档门户（VitePress）

OpsDock 内置中英双语企业级官网与在线文档门户（`apps/docs/`），完整涵盖使用指南、个人/团队/企业分级手册、生产部署运维、系统架构、插件 SDK 与 OpenAPI 开发文档：

```bash
pnpm docs:dev     # 本地预览官网与在线文档门户
pnpm docs:build   # 构建生产静态站点（已配置 .github/workflows/docs.yml 自动部署至 GitHub Pages）
```

## 文档导航

- [开发原则与工程规范（含 SemVer 2.0.0 与 UI 原型先行原则）](docs/development-principles.zh-CN.md)（[English](docs/development-principles.md)）
- [版本规范与产品路线图（`v0.9` → `v1.0 正式版` → `v2.0`）](docs/roadmap.zh-CN.md)（[English](docs/roadmap.md)）
- [UI 原型设计归档库（Web P0/P1 · Desktop · Mobile）](docs/design/prototypes/README.md)
- [实施进度总表（首期 68 项 + P1 扩展）](docs/implementation-status.md)
- [验收与交付报告（含 7 问解答与基准实测）](docs/verification-report.md)
- [技术栈决策记录 ADR-0001](docs/decisions/0001-stack.md)
- [UI 原型先行决策记录 ADR-0002](docs/decisions/0002-ui-prototype-first.md)
- [更新日志（`v0.1.0` → `v1.0.0` 正式版）](CHANGELOG.zh-CN.md)（[English](CHANGELOG.md)）
- [个人/团队/企业分级版本与功能开关指南](docs/guides/edition-management.zh-CN.md)（[English](docs/guides/edition-management.md)）
- [原地升级、备份与回滚运维手册](docs/guides/upgrade-and-rollback.zh-CN.md)（[English](docs/guides/upgrade-and-rollback.md)）
- [生产安全上线自检清单](docs/guides/production-security-checklist.zh-CN.md)（[English](docs/guides/production-security-checklist.md)）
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
