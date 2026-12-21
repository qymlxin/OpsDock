> **语言**: [English](roadmap.md) | **简体中文**

# OpsDock · 版本规范与产品路线图

> OpsDock 严格遵循 **SemVer 2.0.0**（`vMAJOR.MINOR.PATCH`）。本路线图聚焦一级（`MAJOR`）与二级（`MINOR`）版本规划；三级补丁版（`PATCH`）专用于突发 Bug 修复、安全补丁与 CI/打包热修（保证零新功能、零新数据库迁移）。

## 已发布里程碑（`v0.1.0` – `v1.2.0`）

- **`v0.1.0` – `v0.5.0`**：M0–M7 核心控制面、P1 核心与深度治理、P2 效能/Redis/多云 FinOps/S3/运维治理深化，以及 P3 边缘节点/受控自愈/IaC/容灾/多网关迁移。
- **`v0.6.1`**：生产级多架构 Docker（GHCR）、Kubernetes Helm Chart 与全平台 Tauri 2 桌面安装包（macOS `.app`、Linux `.deb`、Windows `NSIS .exe`）。
- **`v0.7.0`**：`PRODUCT.md` 附录 A 100% 全生态闭环（SLO 错误预算、事件复盘与脱敏链路、MQ 受控重放、DB 恢复演练/多方言/RLS、Nacos/GitOps、OS 补丁、CI 配额、凭据轮换与带痕审计导出）。
- **`v0.8.0`**：Web 体验与新手引导全面改版（侧边栏分组、`⌘K` 命令面板、四步新手引导 + 一键演示数据填充、`PROD` 守卫横幅、统一空状态与 `en-US` 零中文残留）。
- **`v0.9.0`**：个人 / 团队 / 企业三级分级引擎、双库动态功能开关与 JSON 清单热更新、令牌桶限流（`429 RATE_LIMITED`）、安全响应头与 Pre-GA 就绪度评分卡。
- **`v0.10.0`**：可视化 RBAC 权限矩阵（实时同步 Casbin）、受控留痕运维控制台（高危命令阻断 + 不可篡改审计录屏）及生产运维手册。
- **`v1.0.0`（GA 正式版）**：OpenAPI `v1` / Go Plugin SDK `v1` / Goose v1–v8 契约冻结、全量认证测试通过并建立 `release/v1.0` LTS 维护分支。
- **`v1.1.0`（企业级 IAM 与极简声明式配置）**：Epoch 缓存 Casbin 引擎、层级用户与嵌套组继承、显式拒绝优先 ABAC 属性策略、SHA-256 作用域 PAT、LDAP/SAML/飞书/钉钉目录同步、分角色 SQL 脱敏策略、工作区级版本覆写、分组复选框角色矩阵、4 层 CD 导航信息架构与 10 行声明式分级配置。

---

## 最新已发布：`v1.2.0` — 独立运维治理闭环、资源配额、GPU 算力运维与执行器去模拟化

> 定位：独立运维与资源控制平台（**本版本暂不接入 AI**）。全部新增能力遵循 `opsdock.plugin/v1` 插件装配、SQLite + PostgreSQL 16 双库一致与 OpenAPI/SDK 零漂移契约。

1. **治理闭环与资源配额插件（`quota`）**：
   - `releases` 经 `internal/ports` Hook 强制联动变更冻结窗、SLO 错误预算、多级审批策略（会签法定人数与显式拒绝）以及 HPA 副本守卫。
   - `database` 经 `EnterpriseIAMStore` 联动角色动态 SQL 列脱敏，并补齐 SQL 工单提交/审批/查询的完整 RBAC 鉴权。
   - `edition` 工作区版本覆写与配额正式接入 `/api/v1/capabilities` 与 HTTP 路由门控；`access` 临时授权即时失效 Casbin Epoch 缓存并支持跨工作区定时自动回收；统一 `ActionCatalog` 与 `capabilities` 动作键。
   - 新增双库 `quota` 插件（挂入「安全与系统 / 系统设置与版本」），支持工作区/项目/主体级资源配额、作业并发与单次发布爆炸半径上限拦截，新增独立错误码 `QUOTA_EXCEEDED`（`403`/`422`，区分 `429 RATE_LIMITED`）并补全双语 i18n。
2. **GPU 算力运维插件族（`gpu.*`，挂入基础设施）**：
   - `gpu.inventory`：节点/显卡/显存 VRAM/CUDA/MIG/健康台账；支持 SSH `nvidia-smi`、纯 HTTP DCGM Exporter、经 `ports` 复用 K8s 节点标签以及离线沙箱模式。
   - `gpu.quota`：卡数/显存/MIG 配额管理，支持 TTL 租约申请、续期、超期自动回收与抢占保护。
   - `gpu.telemetry`：利用率/温度/ECC/XID 故障监测、故障卡隔离标记与闲置卡 FinOps 降本建议。
   - 明确收口既有 `example.model`（消除重复并存），补齐模型显存/CUDA/推理引擎兼容预检，增强 `deploy.kubernetes`（`nvidia.com/gpu`、MIG）与 `deploy.docker`（`--gpus`）。
3. **既有执行器「去模拟化」（保留 sandbox，补齐 live 真实执行）**：
   - `deploy.kubernetes`：多集群 per-target kubeconfig、完整 Manifest 渲染、线上 Live Diff、尊重 PDB 的安全驱逐/维护与实时 HPA 感知。
   - `deploy.docker` / `deploy.systemd` / `deploy.pm2`：增加可控 `live` 真实执行模式（保留确定性 `sandbox`）。
   - `job.ssh` / `job.shell` 与审计终端：`job.ssh` 增加 HostKey 指纹校验与持久化幂等，`job.shell` 受控执行，审计终端对接真实 `ports.JobExecutor`。
   - 调度器与可插拔适配器：`ScheduledJob` 接入 scheduler Cron 定时循环，自愈、多云与 MQ 补齐可插拔真实适配器接口与实现。

---

## `v1.2.0` 后持续演进（`v1.3.0` – `v2.0.0`）

| 版本 | 主题 | 核心能力规划 |
| --- | --- | --- |
| **`v1.3.0`** | 实时交互运维与可观测闭环 | WebSocket 实时 SSH/K8s 终端（含审计录屏）、容器实时日志流、基于拓扑与链路的根因关联视图 |
| **`v1.4.0`** | 进程外开放插件生态 | gRPC 进程外插件协议（无需重编主二进制即可加载社区插件）、签名插件索引与 `opsdock plugin` CLI |
| **`v1.5.0`** | 安全护栏 AI 运维副驾驶 | 基于 Diff / SLO / 拓扑的只读风险解读与 Runbook 建议；严守零静默变更、全写操作人工审批红线 |
| **`v2.0.0`** | 多控制面联邦与下代契约 | 跨地域弱网自治多控制面联邦、Plugin Protocol v2、集中清理 `v1.x` 废弃旧接口与配置包袱 |
