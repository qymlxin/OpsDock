> **语言**: [English](CHANGELOG.md) | **简体中文**

# 更新日志 (CHANGELOG)

本文件遵循 **SemVer 2.0.0** 与 **Conventional Commits** 记录 OpsDock 全部重要版本演进。

## [v1.0.0] — 首个正式生产可用大版本（GA）

### 契约冻结与全量认证
- **正式契约冻结**：冻结 OpenAPI `v1`（`api/openapi.yaml`）、`@opsdock/sdk`、Go Plugin SDK `v1`、YAML v1 配置规范以及 SQLite / PostgreSQL 16 增量迁移契约（Goose v1–v8）。
- **建立长期维护分支**：创建 `release/v1.0` 分支，确保后续 `v1.0.Z` 安全与缺陷补丁零新功能、零新迁移安全升级。
- **全量认证大测试通过**：
  - `./scripts/check-codegen.sh`（sqlc 零差异、SDK 零漂移、13 个 Go 测试包在 SQLite + PG16 全绿、精简二进制、前端 typecheck/Vitest/Vite/边界检查、Rust Tauri 2 4/4）。
  - 本机 7 大真实 Docker 容器端到端套件全绿（K3s v1.31.4、MySQL 8.4、PG 18、OpenSSH、Prometheus 3.2、NGINX、Redis 8、MinIO S3）。
  - 真实 Google Chrome Playwright E2E 跑通个人/团队/企业三级实时切换、单功能开关、新手引导、`⌘K`、可视化 RBAC、受控审计终端、双目标发布回退及 `en-US` 零中文残留。
  - 全部 6 套官方 YAML 配置预设与 `./scripts/verify-m0.sh` 全绿通过。

## [v0.10.0] — 可视化 RBAC 权限矩阵、受控审计控制台与生产运维手册
- 新增 Goose v8 双库持久化与 `rbacconsole` 插件：6 套内置角色 + 自定义角色、主体绑定实时同步 Casbin 策略表、有效权限实时模拟器。
- 新增受控审计运维控制台：内置高危命令阻断护栏（`rm -rf /`、`mkfs`、`dd if=`、`DROP DATABASE` 等）与不可篡改会话录屏审计。
- 补齐中英双语《分级版本与开关管理指南》《原地升级与回滚手册》《生产安全上线自检清单》。

## [v0.9.0] — 个人 / 团队 / 企业分级版本引擎、动态功能开关与 Pre-GA 安全加固
- 新增插件化三级版本控制面（`internal/modules/edition`、Goose v7），提供 `configs/editions/{personal,team,enterprise}.yaml` 与 `opsdock edition show` CLI。
- 支持运行期切换版本、单功能三态开关（`inherit` / `enabled` / `disabled`）及功能清单 JSON 热更新，联动 `/api/v1/capabilities` 与服务端 `503 CAPABILITY_DISABLED` 强制拦截。
- 新增安全响应头、可配置令牌桶限流（`429 RATE_LIMITED`）与 `/api/v1/system/readiness-report` 生产就绪度评分卡，并正式沉淀 SemVer 2.0.0 规范与双语路线图。

## [v0.8.0] — Web 体验、新手引导与 `⌘K` 命令面板全面改版
- 五大分组能力门控侧边栏、`⌘K` 全局命令面板、四步新手引导 + 一键填充演示数据、`PROD` 生产守卫横幅、统一空状态卡、模式分签登录页与 `en-US` 零中文残留。

## [v0.7.0] — 附录 A 100% 全生态闭环
- 补齐 `PRODUCT.md` 附录 A 全部剩余 15 项（Goose v6）：SLO 错误预算限流、事故复盘与脱敏链路、Kafka/RabbitMQ 死信受控重放、DB 恢复演练/多方言矩阵/RLS、Nacos/Apollo 漂移、CRD/ArgoCD GitOps、Caddy/Kong 策略、OS 补丁分批、CI 配额池、凭据轮换与带痕 SHA-256 审计导出。

## [v0.1.0] – [v0.6.1] — 核心控制面、P1/P2/P3 业务模块与全平台发布
- M0–M7 核心控制面、P1 核心与深度治理、P2 效能/Redis/多云 FinOps/S3/运维治理深化、P3 边缘/自愈/IaC/容灾/多网关迁移，以及 GHCR 多架构镜像、Helm Chart 与 macOS/Linux/Windows 全平台 Tauri 2 桌面安装包发布流水线。
