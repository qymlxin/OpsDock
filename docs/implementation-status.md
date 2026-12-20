# OpsDock · 实施进度记录

> 依据 `docs/opsdock-handoff/CHECKLIST.md` 建立。首期共 40 项架构验收（ARC-01–ARC-40）+ 28 项 P0 业务需求 = 68 项。
> 每次完成里程碑均以真实命令输出、测试文件与证据路径更新本文件。

## 本轮摘要

- **当前阶段**：M0–M7 首期全部里程碑已完成（40 项架构验收 + 28 项 P0 业务需求全部逐项核对完毕）
- **变更集及环境**：Darwin 25.6.0 arm64 / Go 1.26.0 / Node v22.22.0 / pnpm 10.18.3 / Rust 1.97.1 / PG 16.15 / SQLite 3.51.0
- **实跑命令与关键结果**：
  - `./scripts/check-codegen.sh` → **ALL PASS**（sqlc 零差异、OpenAPI SDK 零漂移、Go `-mod=readonly` 构建与全部 8 个测试包 PASS、精简版 `opsdock-minimal` 21 MB、`pnpm install --frozen-lockfile` + typecheck + vitest 10/10 + Web build 228 KB + boundary check PASS、Rust 桌面壳 `cargo test` 3/3 PASS）
  - `./scripts/benchmark-arc20.sh` → 已记录至 `docs/evidence/m7/benchmark-arc20.txt`
  - `ARC-39` 独立提交 `1efb993` → 4 类示例插件零改动 `internal/kernel/`、`internal/modules/approvals/`、`internal/modules/releases/`
- **诚实披露待外部联调项**：见 `docs/verification-report.md` 第三节（Jenkins/钉钉/K8s/Prometheus 真实企业租户凭据联调、Android/iOS 真机/模拟器原生打包、Windows/Linux 桌面端编译）

## M0 架构验收 · 7 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-01 | 全新安装、本地无网络运行并重启 | 已验证 | `tests/m0/m0_acceptance_test.go::TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS；无外网依赖启动、配对、持久化、重启恢复 | M1 扩展任务恢复 |
| ARC-02 | 检查内核依赖和运行分支 | 已验证 | `tests/arch/boundary_test.go::TestARC02_ARC22_KernelDependencyBoundaries` PASS | 后续里程碑持续回归 |
| ARC-03 | 在 A 有权，在 B 无权，直接请求 B | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（403 + 列表过滤 + 脱敏审计） | 持续回归 |
| ARC-21 | 在干净目录按 A5 初始化工程、CLI 和两种配置，校验命名及配置覆盖 | 已验证 | `TestARC21_ServerRejectsTestIdentityAndPlaintextDSN` + `bin/opsdock config check` + `OPSDOCK_INSTANCE_ID` 覆盖 PASS | 持续回归 |
| ARC-22 | 检查依赖图、工具链版本、迁移、生成配置和设计决策 | 已验证 | `docs/decisions/0001-stack.md` + `tests/arch/boundary_test.go` + Goose 内嵌迁移 PASS | M7 复查 sqlc / SDK 生成物 |
| ARC-23 | 注册镜像、配置两类模式，分别写入版本，再重启并重复提交 | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（摘要校验、幂等重放 201、异内容 409、不可覆盖 409、schema 非法 400） | M1 扩展模式升级与引用保护 |
| ARC-24 | 另一工作区按 ID 查询、绑定或枚举未授权的物料与目标，A 的操作者尝试修改 B | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（跨工作区 403 + 脱敏拒绝审计） | 持续回归 |

## M1 架构验收 · 10 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-04 | 切换插件，制造缺失依赖、循环和版本冲突 | 已验证 | `tests/m1/m1_acceptance_test.go::TestARC04_ARC25_PluginDAGCyclesConflictsAndZeroInit` PASS | 持续回归 |
| ARC-05 | 对执行中的插件发起受控停用，再重启 | 已验证 | `TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain` PASS（Drain 阻止新提交、禁用重启 0 工厂调用、历史可读、goroutine 无泄漏） | 持续回归 |
| ARC-06 | 双目标演练，首批注入失败 | 已验证 | `TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain` PASS（T-03 失败、T-04 保持 pending、仅回退 T-03、事件可重放） | 持续回归 |
| ARC-25 | 在沙箱增加第三种物料提供者，注册、禁用、恢复，再制造同 ID 或模式冲突 | 已验证 | `plugins/materials/model` (`ai.tensorrt`) + `TestARC04_ARC25_PluginDAGCyclesConflictsAndZeroInit` PASS | 持续回归 |
| ARC-26 | 双目标引用同一镜像、不同配置版本，再增加第二个同类配置角色 | 已验证 | `TestM1_ContractVectors_D01_to_D12` (D01/D02) + 双 `config.yaml` 角色测试 PASS | 持续回归 |
| ARC-27 | 构造缺少依赖、重复角色、依赖环、版本不归属及不兼容设备 | 已验证 | D03/D04/D05/D08/D09/D10/D11 全部 PASS | 持续回归 |
| ARC-28 | 沙箱用测试审批通过后，分别改物料版本、模板、批次、参数、目标修订或策略 | 已验证 | D06/D12 + 审批绑定摘要重验（修改批次顺序旧审批被拒）PASS | 持续回归 |
| ARC-29 | 只更新配置，再用离线类型只替换模型，注入首批验证失败 | 已验证 | D07 + `ai.tensorrt` 兼容校验 PASS | 持续回归 |
| ARC-30 | 模拟无逆向操作的迁移步骤和结果未知的非幂等命令 | 已验证 | `db.migration` 不可逆披露、阻断自动回退、共享 DB-01 去重为 1 步、unknown 零自动重放 PASS | 持续回归 |
| ARC-31 | 停用物料提供者、升级模式，尝试清理仍被引用的旧版本 | 已验证 | `material_version_refs` 引用保护阻断删除被引用版本 `prod-a-v9` PASS | 持续回归 |

## M2 架构验收 · 8 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-07 | SQLite 与 PostgreSQL 运行相同业务契约测试 | 已验证 | `tests/storage/contract_test.go::TestARC07_ARC32_DualStorageContract` (sqlite + postgres16) PASS (1.29s) | 持续回归 |
| ARC-08 | API 一创建，API 二读取，同键并发重发以及同键改参数 | 已验证 | `tests/m2/multireplica_test.go::TestM2_MultiReplica_2API_2Scheduler_2Worker` PASS（6 独立进程；并发同键返回同一 releaseId，异参 409） | 持续回归 |
| ARC-09 | 两调度器同时触发同一到期计划，增加再减少 worker | 已验证 | `TestM2_MultiReplica_2API_2Scheduler_2Worker` PASS（2 scheduler 唯一约束仅触发 1 单） | 持续回归 |
| ARC-10 | 在认领后、外部受理后、结果提交后分别中断 worker | 已验证 | 双存储 fencing-token 拒绝旧代次 + worker 1 SIGKILL 后 worker 2 接管完成 PASS | 持续回归 |
| ARC-11 | 断开事件流换副本重连，重复事件、过期游标及撤权 | 已验证 | API1→API2 游标续传无遗漏 + 活跃 SSE 流撤权立即输出 `auth_revoked` 并断开 PASS | 持续回归 |
| ARC-12 | 热点写入期间滚动重启并使一台节点保留旧插件版本 | 已验证 | 无 `deploy.sandbox` 的 `wrk-old` 零认领任务（修复了空 `activePlugins` SQL 过滤缺陷）PASS | 持续回归 |
| ARC-32 | 在两种存储上运行相同组合样例，用两个 API 交叉创建和读取修订 | 已验证 | `TestARC07_ARC32_DualStorageContract` + 跨 API 读写 PASS | 持续回归 |
| ARC-33 | 混跑不同插件版本的 worker，切换代次并在外部受理后断开旧节点 | 已验证 | `wrk-old` 零误领 + fencing-token 拒绝旧代次 PASS | 持续回归 |

## M3 架构验收 · 2 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-13 | 一份前端连接两种运行模式并切换目标 | 已验证 | `api/openapi.yaml` (3.1.1) + `@opsdock/sdk` (`pnpm sdk:check` 零漂移) + `apps/web` 同源构建 (`225.13 kB`) + `tests/m3/web_serving_test.go` PASS；支持 local 配对 / remote 令牌双模式及目标切换 | 可选：无头 Playwright 截图联调 |
| ARC-34 | 用注册模式生成表单、预览和逐目标差异，同时撤销操作权限 | 已验证 | `packages/client-core/tests/client-core.test.ts` (5/5 PASS)：标准字段渲染、未知必填项阻断保存、未编辑字段保留、实例切换 epoch 丢弃迟到响应、`GenericSchemaForm` + `DiffTable` | 持续回归 |

## M4 架构验收 · 3 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-14 | 运行桌面安装包，分别使用本机和远端，再退出 | 已验证 | `apps/desktop/src-tauri` `cargo test` 3/3 PASS + `cargo build --release` PASS（本机 Go sidecar 握手成功、纯远端零 sidecar、退出仅回收自有进程且独立守护进程存活、单实例锁）；平台：macOS arm64 已验证，Windows/Linux 待目标系统编译 | 持续回归 |
| ARC-15 | 两实例使用相同目标 ID，切换时延迟旧响应 | 已验证 | `apps/desktop/tests/isolation.test.ts` PASS（同 `T-DEMO-A` 切换实例后延迟响应被 epoch 守卫丢弃，返回 499） | 持续回归 |
| ARC-35 | 在桌面复用同一模式，切换本地和远端，再发送旧实例事件 | 已验证 | 桌面壳复用 `apps/web/dist` 与 `@opsdock/client-core`/`@opsdock/sdk`，远端模式不启动本地插件与 sidecar | 持续回归 |

## M5 架构验收 · 2 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-16 | Android 设备查看同一发布，后台恢复、断网与授权失效 | 待外部联调 | `apps/mobile/src/mobileController.ts` + `apps/mobile/tests/mobile.test.ts` (3/3 PASS)：同 `releaseId`/`planDigest`、禁回环、离线零自动提交、恢复撤权清会话 | 待启动 Android 模拟器与完整 Xcode 环境完成真机/模拟器 UI 验收 |
| ARC-36 | App 查看同一组合、遇到缺失控件后离线重连并撤权 | 待外部联调 | `apps/mobile/tests/mobile.test.ts` PASS（未知专用控件只读降级阻断保存、离线阻断、撤权生效） | 待真机/模拟器验收 |

## M6 架构验收 · 4 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-17 | 禁用 OA、重复通知、修改已批计划，尝试继续生产变更 | 待外部联调 | `plugins/approval/dingtalk` + `tests/m6/m6_cd_flow_test.go` PASS（HMAC 验签、仅 finish 终态放行、禁用 OA 阻断不降级免审、修改摘要失效） | 待真实企业钉钉租户联调 |
| ARC-18 | 发布真实测试制品，指标断流，再模拟目标异常 | 待外部联调 | `plugins/observe/links` + `plugins/deploy/kubernetes` + `tests/m6/m6_cd_flow_test.go` PASS（Prometheus 空样本返回 `missing_metrics`、k8s `dryRun=All` 失败零写入） | 待真实测试集群与 Prometheus 联调 |
| ARC-37 | 在获准的测试租户执行真实 CI、审批与部署，批准后改一个物料，再重放审批通知 | 待外部联调 | `plugins/ci/jenkins` + `plugins/approval/dingtalk` + `tests/m6/m6_cd_flow_test.go` 协议契约 PASS | 待真实 Jenkins/钉钉/K8s 租户联调 |
| ARC-38 | 不同构建来源产出兼容镜像交给同一部署器，再对两个目标模拟一次共享迁移 | 待外部联调 | 统一 `artifact.oci` 契约无语言特判 + 共享 `DB-01` 迁移去重为 1 步 | 待真实双源构建与实库联调 |

## M7 架构验收 · 4 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-19 | 复原备份，旧任务仍在运行或状态未知 | 已验证 | `internal/bootstrap/backup.go` + `backup_postgres.go` + `tests/m7/backup_restore_test.go` PASS（恢复自动进入 `recovery_mode=true` 阻断二次派发，在途任务可审计，服务目录可读） | 持续回归 |
| ARC-20 | 比较本地最小与扩展组合，比较一副本与多副本 | 已验证 | `scripts/benchmark-arc20.sh` + `docs/evidence/m7/benchmark-arc20.txt`（standard 76 MB / minimal 21 MB / Web 228 KB / coldStart 40–44 ms / RSS ~40 MB / 6 进程 PG16 零重复副作用） | 持续跟踪 |
| ARC-39 | 用离线插件样例各扩一种数据库连接器、部署器、物料和审批渠道 | 已验证 | 独立提交 `1efb993` + `tests/m7/extensibility_test.go` PASS；`git diff --name-only` 证实 `internal/kernel/`、`approvals/`、`releases/` 零改动 | 持续回归 |
| ARC-40 | 按锁文件干净重建、检查 SDK 与 SQL 生成差异、最小发行包和未启用依赖 | 已验证 | `./scripts/check-codegen.sh` ALL PASS（sqlc + OpenAPI SDK 零差异、`-mod=readonly`、`--frozen-lockfile`、`opsdock_minimal`、`cargo test`） | 持续回归 |

## P0 业务需求 · 28 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| CAT-01 | 服务目录 | 已验证 | `internal/modules/catalog` + M0 测试 | 持续回归 |
| CAT-02 | 部署单元 | 已验证 | `deployment_units` 表 + `POST/GET /api/v1/services/{id}/units` | M3 UI 展示 |
| CAT-03 | 环境与目标绑定 | 已验证 | `targets` 表（`bindingRevision` 乐观锁）+ M0 测试 | 持续回归 |
| CI-01 | 接收外部构建结果 | 待外部联调 | `plugins/ci/jenkins` Webhook HMAC 验签与产物入库契约 PASS | 待真实 CI 联调 |
| CI-02 | 首个 CI 连接器 | 待外部联调 | `plugins/ci/jenkins` (`Trigger`/`GetRun`/`Cancel`/`VerifyWebhook`) 模拟服务 PASS | 待真实 Jenkins 联调 |
| CI-03 | 制品晋级 | 已验证 | 不可变 `sha256:` 摘要固定（`deploy.kubernetes` 拒绝无摘要部署） | 持续回归 |
| TPL-01 | 版本化服务模板 | 已验证 | `internal/modules/templates` + `service_templates` 表 | M3 UI |
| TPL-02 | 配置分层 | 已验证 | `MergeConfigLayers` 来源追踪 + 生产保护字段禁止覆盖 | 持续回归 |
| TPL-03 | 发布快照与差异 | 已验证 | `ComputePlanDigest` + `deploy.sandbox` diff 渲染 | 持续回归 |
| REL-01 | 发布单 | 已验证 | `internal/modules/releases` + API | M3 UI |
| REL-02 | 发布预检 | 已验证 | `EvaluateBundle` 完整 7 步校验 + D01–D12 PASS | 持续回归 |
| REL-03 | 分批与互斥 | 已验证 | `batches` 顺序执行 + `resource_locks` 互斥 | M2 多副本验证 |
| REL-04 | 执行状态与恢复 | 已验证 | 完整状态机 + `reconcile` 对账 + 乐观锁 | M2 断电/SIGKILL 接管 |
| REL-05 | 健康验证 | 已验证 | `health` / `missing_metrics` 暂停语义 | M6 Prometheus 接入 |
| REL-06 | 按目标回退 | 已验证 | `RollbackTarget` 仅回退受影响目标 | 持续回归 |
| RUN-01 | Kubernetes 首个部署器 | 待外部联调 | `plugins/deploy/kubernetes`（真实 `k8s.io/client-go` 隔离于插件内）`dryRun=All`/`Apply`/`Rollback` PASS | 待真实 K8s 测试集群联调 |
| RUN-02 | 工作负载视图 | 待外部联调 | `Observe` 读取 Deployment/Pods/Events/Logs（mock K8s API wire PASS） | 待真实 K8s 联调 |
| IAM-01 | 统一身份 | 已验证 | `local-pairing` 一次性配对 + 会话哈希 + 撤销（OIDC 服务端待 M6 联调） | M6 联调 OIDC |
| IAM-02 | 资源级授权 | 已验证 | `internal/platform/authz` Casbin + 目标/工作区范围强校验 | 持续回归 |
| IAM-03 | 钉钉审批 | 待外部联调 | `plugins/approval/dingtalk` 协议契约测试 PASS（禁节点同意冒充终态） | 待真实钉钉租户联调 |
| IAM-04 | 审批与执行绑定 | 已验证 | `internal/modules/approvals` 禁自批 + 绑定 `planDigest` + 旧审批失效 PASS | 持续回归 |
| IAM-05 | 机密引用 | 已验证 | `internal/platform/secrets` 仅允许 `env:`/`file:` + 日志/审计脱敏 | 持续回归 |
| IAM-06 | 变更时间线 | 已验证 | `internal/platform/audit` 追加式脱敏审计表与 API | M1 增加发布事件流 |
| OBS-01 | 接入现有监控 | 待外部联调 | `plugins/observe/links` Prometheus 查询与 Grafana 深链构建 PASS | 待真实监控源联调 |
| OBS-02 | 日志入口 | 待外部联调 | `BuildLogsLink` 按服务/目标/时间窗口生成深链 PASS | 待真实日志平台联调 |
| PLT-01 | 执行边界 | 已验证 | `ClaimNextJob` 租约与代次 + 控制端/执行端分离 | M2 多副本验证 |
| PLT-02 | 平台可恢复性 | 已验证 | SQLite 在线备份与恢复模式 + `opsdock backup/restore`（M7 补齐 PG16 备份回归） | M7 |
| PLT-03 | 连接器容错 | 已验证 | 回调去重 `external_events` + 幂等锁 + 跨副本事件续传 | M6 联调外部渠道 |
