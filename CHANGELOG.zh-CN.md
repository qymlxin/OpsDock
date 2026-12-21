> **语言**: [English](CHANGELOG.md) | **简体中文**

# 更新日志 (CHANGELOG)

本文件遵循 **SemVer 2.0.0** 与 **Conventional Commits** 记录 OpsDock 全部重要版本演进。

## [v1.2.0] — 独立运维治理闭环、资源配额、GPU 算力运维与执行器去模拟化

> 定位：独立运维与资源控制平台（**本版本暂不接入 AI**）。全部新增能力通过 `opsdock.plugin/v1` 插件装配，保证 SQLite + PostgreSQL 16 双库一致（Goose v10）与 OpenAPI/SDK 零漂移。

### 治理闭环与资源配额插件（`quota`）
- **发布治理 Hook 强制联动**：`releases` 经 `internal/ports` Hook 强制联动变更冻结窗、SLO 错误预算、多级审批策略（会签法定人数与显式拒绝）及 HPA 副本守卫，严守跨模块零横向 import。
- **分角色动态 SQL 脱敏与工单鉴权**：`database` 接入 `EnterpriseIAMStore` 动态执行按角色配置的 SQL 敏感列脱敏，并补齐 SQL 工单提交、审批与列表查询的完整 RBAC 鉴权。
- **工作区覆写/配额门控与 JIT 自动回收**：`edition` 工作区覆写与配额正式接入 `/api/v1/capabilities` 与 HTTP 路由门控；`access` 临时授权即时失效 Casbin Epoch 缓存并支持跨工作区定时自动回收；统一 `ActionCatalog` 与 `capabilities` 动作键。
- **双库资源配额插件（`quota`）**：新增 `quota_rules`（Goose v10），支持工作区/项目/主体级资源配额、作业并发与单次发布爆炸半径上限拦截，新增独立错误码 `QUOTA_EXCEEDED`（HTTP `422`，区分 `429 RATE_LIMITED`）、双语 i18n 与 Web 配额治理面板。

### GPU 算力运维插件族（`gpu.*`）与模型预检
- **`gpu.inventory`**：统一节点/显卡/VRAM/CUDA/MIG/健康台账，支持 SSH `nvidia-smi` CSV、纯 HTTP DCGM Exporter、经 `ports.K8sClusterInspector` 复用 K8s 节点标签（严守全仓仅 `plugins/deploy/kubernetes/` 允许 import `k8s.io/`）与离线沙箱模式。
- **`gpu.quota`**：卡数、显存与 MIG 切片配额，支持带 TTL 的 GPU 租约申请、续期、超期自动回收与抢占保护（超限返回 `QUOTA_EXCEEDED`）。
- **`gpu.telemetry`**：利用率、温度、ECC 纠错与 XID 故障监测、故障卡隔离/解封标记（cordon/uncordon）与闲置卡 FinOps 建议。
- **`example.model` 原地演进与 GPU 发布增强**：原地演进 `plugins/materials/model`（消除重复模型插件并存）补齐显存/CUDA/推理引擎/MIG 兼容预检；增强 `deploy.kubernetes`（`nvidia.com/gpu`、`nvidia.com/mig-*`）与 `deploy.docker`（`--gpus`）。

### 既有执行器「去模拟化」（Live 与 Sandbox 并存）
- **多集群 Kubernetes 执行器**：支持按目标经 `SecretStore` 加载 `kubeconfigRef` / context / host+token、完整 Deployment + Service + ConfigMap 渲染、线上真实集群 Live Diff、标签作用域 `Observe`、真 `previous` 版本 `Rollback` 及遵循 PDB 的安全驱逐 `CordonAndEvictNode`。
- **主机执行器与加固作业执行器**：`deploy.docker` / `deploy.systemd` / `deploy.pm2` 新增可选 `live` 真实执行模式（默认保留 `sandbox`）；`job.ssh` 新增 SHA-256 HostKey 指纹校验与跨重启双库持久化幂等（`job_idempotency_records`）；`job.shell` 支持受控 `live` 执行与白名单；`rbacconsole` 审计终端对接真实 `ports.JobExecutor`。
- **Cron 调度循环与可插拔真实适配器**：`ScheduledJob` 接入 scheduler Cron 循环（错失高危窗口挂起为 `pending_confirmation`），并为自愈（`edgeauto`）、HTTP 多云资产发现（`cloudops`）、可配置区域 S3 SigV4 以及 RabbitMQ/Kafka HTTP 队列巡检与死信受控重放（`ecosystem`）补齐可插拔真实适配器。

## [v1.1.0] — 企业级 IAM、Epoch 缓存 Casbin、真 ABAC、作用域 PAT 与 10 行声明式配置

### 企业级权限体系与性能跃升
- **Epoch 缓存 Casbin 鉴权引擎**：升级 `internal/platform/authz`，实现按工作区缓存的 `*casbin.Enforcer`、单调版本号 + 原子存储修订号 0ms 瞬时失效与 5s 跨副本兜底 TTL，彻底消除旧版每次请求全量查库重建引擎的性能瓶颈。
- **用户与嵌套组织架构目录（Goose v9 双库）**：SQLite 与 PostgreSQL 16 同步新增 `iam_users`、`iam_groups`、`iam_group_members`，鉴权时自动防环递归展开上级组权限（`alice → pay-team → eng-dept`）。
- **真 ABAC 属性访问控制**：新增 `iam_abac_rules`，实时联动目标属性（`environment`、`isProduction`、`tier`、`owner`），严格遵守**显式 `deny` 永远高于 `allow`**。
- **最小权限服务账号与 PAT 令牌**：新增 `iam_tokens`（`opd_pat_...`，明文仅展示一次，仅落库 SHA-256 摘要），直接接入 `identity.Service.Authenticate()` 并与鉴权动作/目标范围强制取交集，支持秒级吊销（`401`）。
- **企业目录同步与分角色 SQL 脱敏**：新增 LDAP / AD / SAML 2.0 / 飞书 / 钉钉群组映射预演与同步（`POST /api/v1/iam/directory-sync/{preview,apply}`）及按角色配置敏感列脱敏策略（`iam_field_mask_policies`）。

### 极简声明式配置与体验优化
- **10 行声明式分级配置**：配置 `edition: personal | team | enterprise` 自动展开对应官方插件集（`profile=server` 自动排除 `approval.sandbox`），支持 `plugins.extra` / `plugins.disable` 增量覆盖，`configs/editions/*.yaml` 精简约 75%。
- **工作区级版本覆写与统一系统自检**：新增 `workspace_edition_overrides`（`GET/PUT /api/v1/edition/workspaces/{ws}`）与 `GET /api/v1/system/settings/check` 实时展示 Casbin 缓存命中与声明式插件展开状态。
- **分组复选框角色矩阵与全量原型审计**：用可视化分组复选框彻底替代手填动作串，补全全部 15 个界面原型预览归档，并发布《企业级差距评估与必要性分级规划》。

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
