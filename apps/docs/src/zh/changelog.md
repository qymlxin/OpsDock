# 更新日志 (Changelog)

全部正式版本均发布在 [GitHub Releases](https://github.com/qymlxin/OpsDock/releases)，提供全平台二进制、Tauri 2 原生桌面安装包、SHA-256 校验文件及 GHCR 多架构容器镜像。

## `v1.2.0` — 独立运维治理闭环、资源配额、GPU 算力运维与执行器去模拟化

- **治理闭环与双库 `quota` 插件（Goose v10）**：`releases` 经 `internal/ports` Hook 强制联动冻结窗、SLO 错误预算、多级审批会签/拒绝与 HPA 副本守卫；分角色动态 SQL 脱敏与工单 RBAC；工作区/项目/主体级配额插件与独立错误码 `QUOTA_EXCEEDED`（HTTP `422`）；临时授权即时清缓存与跨工作区自动回收；统一 `ActionCatalog`。
- **GPU 算力运维插件族（`gpu.*`）**：新增 `gpu.inventory`（SSH `nvidia-smi`、纯 HTTP DCGM、经 `ports` 复用 K8s 节点标签与离线沙箱）、`gpu.quota`（卡数/显存/MIG 配额、TTL 租约与抢占保护）、`gpu.telemetry`（利用率/温度/ECC/XID 监测、故障隔离与闲置 FinOps 建议）、`example.model` 原地演进显存/CUDA/推理引擎预检，以及 K8s `nvidia.com/gpu`/MIG 与 Docker `--gpus`。
- **执行器去模拟化与真实适配器**：多集群 per-target K8s kubeconfig、真实 Live Diff、真回滚与 PDB 安全驱逐；Docker/systemd/PM2 可选 `live` 模式；`job.ssh` HostKey SHA-256 指纹与双库跨重启持久化幂等；受控 `job.shell` 与审计终端对接真实 `JobExecutor`；`ScheduledJob` Cron 循环与自愈/多云/RabbitMQ/Kafka 可插拔真实适配器。*定位独立运维与资源控制平台，本版本暂不接入 AI。*

## `v1.1.0` — 企业级 IAM、Epoch 缓存 Casbin、真 ABAC、作用域 PAT 与 10 行声明式配置

- **Epoch 缓存 Casbin 引擎**：按工作区缓存策略引擎 + 单调版本号 0ms 瞬时失效 + 5s 跨副本兜底 TTL，彻底消除每次请求查库重建瓶颈。
- **企业级 IAM（Goose v9 双库）**：用户与嵌套用户组递归继承、显式拒绝优先 ABAC 属性策略（`env=prod`）、明文仅展示一次的 SHA-256 作用域 PAT（`opd_pat_...`）、LDAP/SAML/飞书/钉钉目录同步预演与应用、分角色 SQL 敏感列脱敏。
- **10 行声明式配置与矩阵升级**：`edition:` 自动展开插件 + `plugins.extra`/`disable` 增量覆写、工作区级版本覆写、分组复选框角色矩阵与统一系统自检。

## `v1.0.0` — 首个正式生产可用大版本（GA）

- **GA 契约冻结**：正式冻结 OpenAPI `v1`、`@opsdock/sdk`、Go Plugin SDK `v1`、YAML v1 配置规范以及 Goose v1–v8 双库增量迁移。
- **长期维护分支**：建立 `release/v1.0` 分支用于零风险 `v1.0.Z` 安全与缺陷补丁。
- **全量认证大测试通过**：13 个 Go 测试包（SQLite + PG16）、7 容器真实 Docker 集成套件、真实 Google Chrome Playwright E2E（覆盖三大分级）、6 套 YAML 配置预设与跨平台发行包冒烟测试全绿。

## `v0.10.0` — 可视化 RBAC 权限矩阵与受控审计终端

- Goose v8 双库持久化 + `rbacconsole` 插件，提供 6 套内置角色与自定义角色并实时同步 Casbin，附带有效权限实时模拟器。
- 受控审计运维控制台：内置高危命令阻断护栏（`rm -rf /`、`mkfs`、`dd if=`、`DROP DATABASE` 等）与不可篡改会话录屏。
- 补齐中英双语《分级版本与开关指南》《原地升级与回滚手册》《生产安全上线自检清单》。

## `v0.9.0` — 个人 / 团队 / 企业分级版本与 Pre-GA 加固

- 插件化三级分级引擎（`internal/modules/edition`，Goose v7）、三套官方预设（`configs/editions/*.yaml`）与 `opsdock edition show` CLI。
- 支持运行期切换分级、单功能三态开关（`inherit` / `enabled` / `disabled`）与 JSON 清单热更新，服务端路由强制拦截（`503 CAPABILITY_DISABLED`）。
- 安全响应头、令牌桶限流（`429 RATE_LIMITED`）与 `/api/v1/system/readiness-report` 就绪评分卡。

## `v0.8.0` — Web 体验、新手引导与 `⌘K` 命令面板

- 五大分组能力门控侧边栏、`⌘K`/`Ctrl+K` 命令面板、四步新手引导 + 一键演示数据填充、`PROD` 守卫横幅、统一空状态与 `en-US` 零中文残留。

## `v0.7.0` — 附录 A 100% 全生态闭环

- 补齐附录 A 全部剩余 15 项能力（SLO 错误预算、事故复盘、MQ 受控重放、DB 恢复演练/多方言/RLS、Nacos/GitOps、OS 补丁、CI 配额、轮换与带痕审计导出）。

## `v0.1.0` – `v0.6.1` — 核心控制面、P1/P2/P3 模块与全平台发布

- M0–M7 核心控制面、P1–P3 全量业务模块、GHCR 多架构镜像、Helm Chart 与 macOS/Linux/Windows 全平台 Tauri 2 安装包。
