> **语言**: [English](implementation-status.md) | **简体中文**

# OpsDock · 实施进度记录

> 依据 `docs/opsdock-handoff/CHECKLIST.md` 与 `PRODUCT.md` 建立：覆盖首期 40 项架构验收（ARC-01–ARC-40）+ 28 项 P0 业务需求 + P1 核心扩展业务模块。
> 每一项均以真实命令输出、测试文件与证据路径为准，无外部企业租户凭据的渠道严格如实标注「待外部联调」。

## 本轮摘要

- **当前阶段**：
  - **第一部分（首期 M0–M7 全部本机工程收尾）**：已完成 100% 补齐（OIDC Discovery/JWKS RS256 验签、M6 插件 `Register()` + HTTP 路由、PG16 `pg_dump`/`psql` 恢复模式回归、`sqlcgen` 运行期接入、M2 过期游标 `reload_required` 与外部仅受理 1 次断言、Web 交互表单 + 懒加载 Diff 分包 + 真实 Google Chrome Playwright E2E 截图、Tauri 2 真实 macOS `.app` 打包、React Native/Expo 移动端界面 + Android Hermes 产物导出）。
  - **第二部分（P1 核心与深度治理模块）**：已完成并双库（SQLite + PostgreSQL 16）验证（主机资产与受控批量作业 `OPS-01..06`、主机部署器 `deploy.docker`/`deploy.systemd`/`deploy.pm2` `RUN-04..06`、数据库治理与 SQL 只读脱敏工作台/变更工单 `DB-01..08`、临时授权/到期回收/应急破窗 `IAM-07/10`、飞书 OA 审批插件 `IAM-11`、内置轻量 CI/冻结窗/漂移检测/全局权限检索 `CI-04..07` `REL-08..10` `CAT-06`、以及依赖拓扑影响面 `CAT-05`/多级会签 `IAM-09`/告警静默 `OBS-05`/平台自监控 `PLT-05`/HPA 冲突守卫 `RUN-03`）。
  - **第三部分（P2 / P3 全生态 100% 闭环、全平台发布与 UX 新手引导改版，`v0.2.0` – `v0.8.0`）**：全部在 SQLite + 真实 PostgreSQL 16（Goose v6）实跑通过，覆盖 `PRODUCT.md` 附录 A 全部剩余 15 项（SLO 错误预算、事件复盘与脱敏链路、MQ 受控重放、DB 恢复演练/多方言/RLS、Nacos/Apollo、CRD/GitOps、Caddy/Kong、OS 补丁分批、CI 配额、凭据轮换与带痕审计导出）及 `v0.8.0` Web 体验与新手引导升级（五大分组侧边栏、`⌘K` 命令面板、四步引导与一键演示数据填充、`PROD` 守卫横幅、统一空状态与 `en-US` 零中文残留）；完成 7 大真实 Docker 容器端到端测试、真实 Google Chrome Playwright E2E（2/2 PASS）、多架构 `Dockerfile` / GHCR / `deploy/helm/opsdock/` 与 macOS + Linux + Windows Tauri 2 桌面端发布流水线。
- **变更集及环境**：Darwin 25.6.0 arm64 / Go 1.26.0 / Node v22.22.0 / pnpm 10.18.3 / Rust 1.97.1 / PG 16.15 / SQLite 3.51.0 / Google Chrome + Playwright
- **实跑命令与关键结果**：
  - `./scripts/check-codegen.sh` → **ALL PASS**（sqlc 零差异、OpenAPI SDK 零漂移、Go `-mod=readonly` 构建与 10 个测试包 ALL PASS、`opsdock-minimal` 22 MB、`pnpm install --frozen-lockfile` + typecheck + Vitest 11/11 + Web build + boundary check PASS、Rust Tauri 2 `cargo test` 4/4 PASS）
  - `go test -tags docker_integration -v ./tests/integration/...` → **ALL 7/7 真实容器端到端 PASS (6.81s)**（通过 `deploy/test-stack/docker-compose.yml` 实跑真实 K3s Kubernetes v1.31.4 `dryRun=All`/Apply/Observe/Rollback、真实 MySQL 8.4 & PostgreSQL 18 脱敏查询与审批 DML 工单、真实 OpenSSH Linux `job.ssh`、真实 Prometheus 3.2 `healthy`/`unhealthy`/`missing_metrics`、真实 NGINX `nginx -t`/reload/代理、真实 Redis 8 只读前缀/命令治理、真实 MinIO S3 SigV4 CreateBucket/PutObject/GetObject/ListBuckets 与只读阻断）
  - `pnpm --filter @opsdock/web e2e` → **PASS**（真实 Chrome 跑通配对登录、双目标发布、懒加载 Diff、单目标回退，产出 3 张实景截图于 `docs/evidence/m3/`）
  - `pnpm --filter @opsdock/desktop build` → **PASS**（真实 Tauri 2 安装包 `apps/desktop/src-tauri/target/release/bundle/macos/OpsDock.app`，85.79 MiB，内嵌 Go sidecar）
  - `pnpm --filter @opsdock/mobile export:android` → **PASS**（Expo 52 + React Native 0.76 导出真实 Android Hermes 产物 `index-*.hbc`，1.58 MB）
  - `./scripts/benchmark-arc20.sh` → 已更新至 `docs/evidence/m7/benchmark-arc20.txt`
- **诚实披露待外部联调项**：见 `docs/verification-report.md` 第三节（Jenkins/钉钉/飞书/K8s/Prometheus 真实企业租户凭据联调、Android/iOS 真机或模拟器原生运行、Windows/Linux 桌面端编译）

## M0 架构验收 · 7 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-01 | 全新安装、本地无网络运行并重启 | 已验证 | `tests/m0/m0_acceptance_test.go::TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS；无外网依赖启动、配对、持久化、重启恢复 | 持续回归 |
| ARC-02 | 检查内核依赖和运行分支 | 已验证 | `tests/arch/boundary_test.go::TestARC02_ARC22_KernelDependencyBoundaries` PASS（含全部 P1 模块与插件） | 持续回归 |
| ARC-03 | 在 A 有权，在 B 无权，直接请求 B | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（403 + 列表过滤 + 脱敏审计） | 持续回归 |
| ARC-21 | 在干净目录按 A5 初始化工程、CLI 和两种配置，校验命名及配置覆盖 | 已验证 | `TestARC21_ServerRejectsTestIdentityAndPlaintextDSN` + `bin/opsdock config check` + `OPSDOCK_INSTANCE_ID` 覆盖 PASS | 持续回归 |
| ARC-22 | 检查依赖图、工具链版本、迁移、生成配置和设计决策 | 已验证 | `docs/decisions/0001-stack.md` + `tests/arch/boundary_test.go` + Goose 迁移 + `sqlcgen` 运行期接入 PASS | 持续回归 |
| ARC-23 | 注册镜像、配置两类模式，分别写入版本，再重启并重复提交 | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（摘要校验、幂等重放 201、异内容 409、不可覆盖 409、schema 非法 400） | 持续回归 |
| ARC-24 | 另一工作区按 ID 查询、绑定或枚举未授权的物料与目标，A 的操作者尝试修改 B | 已验证 | `TestM0_OfflineLifecycleMaterialsAuthzAndRestart` PASS（跨工作区 403 + 脱敏拒绝审计） | 持续回归 |

## M1 架构验收 · 10 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-04 | 切换插件，制造缺失依赖、循环和版本冲突 | 已验证 | `tests/m1/m1_acceptance_test.go::TestARC04_ARC25_PluginDAGCyclesConflictsAndZeroInit` + `TestP1_DisabledPluginsHaveZeroFactoryCalls` PASS | 持续回归 |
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
| ARC-07 | SQLite 与 PostgreSQL 运行相同业务契约测试 | 已验证 | `tests/storage/contract_test.go::TestARC07_ARC32_DualStorageContract` + `tests/p1/p1_acceptance_test.go` (sqlite + postgres16) PASS | 持续回归 |
| ARC-08 | API 一创建，API 二读取，同键并发重发以及同键改参数 | 已验证 | `tests/m2/multireplica_test.go::TestM2_MultiReplica_2API_2Scheduler_2Worker` PASS（6 独立进程；并发同键返回同一 releaseId，异参 409） | 持续回归 |
| ARC-09 | 两调度器同时触发同一到期计划，增加再减少 worker | 已验证 | `TestM2_MultiReplica_2API_2Scheduler_2Worker` PASS（2 scheduler 唯一约束仅触发 1 单） | 持续回归 |
| ARC-10 | 在认领后、外部受理后、结果提交后分别中断 worker | 已验证 | 双存储 fencing-token 拒绝旧代次 + worker 1 SIGKILL 后 worker 2 接管完成且外部仅受理 1 次 PASS | 持续回归 |
| ARC-11 | 断开事件流换副本重连，重复事件、过期游标及撤权 | 已验证 | API1→API2 游标续传无遗漏 + 过期游标下发 `reload_required` + 活跃 SSE 流撤权立即输出 `auth_revoked` 并断开 PASS | 持续回归 |
| ARC-12 | 热点写入期间滚动重启并使一台节点保留旧插件版本 | 已验证 | 无 `deploy.sandbox` 的 `wrk-old` 零认领任务 PASS | 持续回归 |
| ARC-32 | 在两种存储上运行相同组合样例，用两个 API 交叉创建和读取修订 | 已验证 | `TestARC07_ARC32_DualStorageContract` + 跨 API 读写 PASS | 持续回归 |
| ARC-33 | 混跑不同插件版本的 worker，切换代次并在外部受理后断开旧节点 | 已验证 | `wrk-old` 零误领 + fencing-token 拒绝旧代次 PASS | 持续回归 |

## M3 架构验收 · 2 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-13 | 一份前端连接两种运行模式并切换目标 | 已验证 | `api/openapi.yaml` (3.1.1) + `@opsdock/sdk` (`pnpm sdk:check` 零漂移) + `apps/web` 同源构建（懒加载 `LazyDiffViewer` 0.43 KB + `LazyP1Panels` 6.73 KB）+ 真实 Chrome Playwright E2E (`apps/web/e2e/workbench.spec.ts`) PASS + 3 张实景截图 `docs/evidence/m3/*.png` | 持续回归 |
| ARC-34 | 用注册模式生成表单、预览和逐目标差异，同时撤销操作权限 | 已验证 | `packages/client-core/tests/client-core.test.ts` (5/5 PASS) + `apps/web/e2e/workbench.spec.ts` 真实浏览器表单、Diff 预览与单目标回退 PASS | 持续回归 |

## M4 架构验收 · 3 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-14 | 运行桌面安装包，分别使用本机和远端，再退出 | 已验证 | 真实 Tauri 2 桌面应用 `apps/desktop/src-tauri`（`tauri = "2"`）`cargo test` 4/4 PASS + `pnpm --filter @opsdock/desktop build` 产出真实 `OpsDock.app` (85.79 MiB，含内嵌 Go sidecar)；macOS arm64 已验证，Windows/Linux 待对应平台编译 | 持续回归 |
| ARC-15 | 两实例使用相同目标 ID，切换时延迟旧响应 | 已验证 | `apps/desktop/tests/isolation.test.ts` + Rust `instance_scoped_credentials_are_isolated` PASS | 持续回归 |
| ARC-35 | 在桌面复用同一模式，切换本地和远端，再发送旧实例事件 | 已验证 | 桌面壳复用 `apps/web/dist` 与 `@opsdock/client-core`/`@opsdock/sdk`，远端模式不启动本地 sidecar | 持续回归 |

## M5 架构验收 · 2 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-16 | Android 设备查看同一发布，后台恢复、断网与授权失效 | 待外部联调 | 真实 React Native 0.76 + Expo 52 移动端界面 `apps/mobile/src/App.tsx` + `mobileController.ts` + Vitest 3/3 PASS + `expo export --platform android` 导出真实 Hermes 产物 `index-*.hbc` (1.58 MB) | 本机无 Android AVD 与完整 Xcode，待真机/模拟器联调 |
| ARC-36 | App 查看同一组合、遇到缺失控件后离线重连并撤权 | 待外部联调 | `apps/mobile/src/App.tsx` + `apps/mobile/tests/mobile.test.ts` PASS（未知专用控件只读降级阻断保存、离线零自动提交、AppState 恢复撤权清会话） | 待真机/模拟器验收 |

## M6 架构验收 · 4 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-17 | 禁用 OA、重复通知、修改已批计划，尝试继续生产变更 | 待外部联调 | `plugins/approval/dingtalk` + `plugins/approval/feishu` + `internal/bootstrap/m6_plugins.go` HTTP 路由接线 + `tests/m6/m6_cd_flow_test.go` PASS | 待真实企业钉钉/飞书租户联调 |
| ARC-18 | 发布真实测试制品，指标断流，再模拟目标异常 | 待外部联调 | `plugins/observe/links` (`/api/v1/observe/{links,health}`) + `plugins/deploy/kubernetes` (`/api/v1/workloads/{targetId}`) + `tests/m6/m6_cd_flow_test.go` PASS | 待真实测试集群与 Prometheus 联调 |
| ARC-37 | 在获准的测试租户执行真实 CI、审批与部署，批准后改一个物料，再重放审批通知 | 待外部联调 | `plugins/ci/jenkins` (`/api/v1/ci/{provider}/{trigger,runs,webhook}`) + `plugins/approval/dingtalk` + `tests/m6/m6_cd_flow_test.go` 协议契约 PASS | 待真实 Jenkins/钉钉/K8s 租户联调 |
| ARC-38 | 不同构建来源产出兼容镜像交给同一部署器，再对两个目标模拟一次共享迁移 | 待外部联调 | 统一 `artifact.oci` 契约无语言特判 + 共享 `DB-01` 迁移去重为 1 步 | 待真实双源构建与实库联调 |

## M7 架构验收 · 4 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| ARC-19 | 复原备份，旧任务仍在运行或状态未知 | 已验证 | `tests/m7/backup_restore_test.go`（SQLite 在线备份恢复 + **真实 PostgreSQL 16 `pg_dump`/`psql` 备份恢复回归**）双双 PASS（自动进入 `recovery_mode=true` 阻断二次派发） | 持续回归 |
| ARC-20 | 比较本地最小与扩展组合，比较一副本与多副本 | 已验证 | `scripts/benchmark-arc20.sh` + `docs/evidence/m7/benchmark-arc20.txt`（standard 77 MB / minimal 22 MB / Web 304 KB / coldStart 42–61 ms / RSS ~40 MB / 6 进程 PG16 零重复副作用） | 持续跟踪 |
| ARC-39 | 用离线插件样例各扩一种数据库连接器、部署器、物料和审批渠道 | 已验证 | 独立提交 `1efb993` + `tests/m7/extensibility_test.go` PASS；`internal/kernel/`、`approvals/`、`releases/` 零改动 | 持续回归 |
| ARC-40 | 按锁文件干净重建、检查 SDK 与 SQL 生成差异、最小发行包和未启用依赖 | 已验证 | `./scripts/check-codegen.sh` ALL PASS（sqlc + OpenAPI SDK 零差异、`-mod=readonly`、`--frozen-lockfile`、`opsdock_minimal`、`cargo test`） | 持续回归 |

## P0 业务需求 · 28 项

| 编号 | 操作或功能 | 状态 | 实现与验证证据 | 未完成与下一步 |
| --- | --- | --- | --- | --- |
| CAT-01 | 服务目录 | 已验证 | `internal/modules/catalog` + Web 服务创建/展示 + Playwright E2E PASS | 持续回归 |
| CAT-02 | 部署单元 | 已验证 | `deployment_units` 表 + `POST/GET /api/v1/services/{id}/units` | 持续回归 |
| CAT-03 | 环境与目标绑定 | 已验证 | `targets` 表（`bindingRevision` 乐观锁）+ Web 目标创建/切换 PASS | 持续回归 |
| CI-01 | 接收外部构建结果 | 待外部联调 | `POST /api/v1/ci/{provider}/webhook` HMAC 验签、去重与不可变 `artifact.oci` 入库 PASS | 待真实 CI 联调 |
| CI-02 | 首个 CI 连接器 | 待外部联调 | `plugins/ci/jenkins` + `POST /api/v1/ci/{provider}/trigger` + `GET .../runs` 模拟服务 PASS | 待真实 Jenkins 联调 |
| CI-03 | 制品晋级 | 已验证 | 不可变 `sha256:` 摘要固定（`deploy.kubernetes` 拒绝无摘要部署） | 持续回归 |
| TPL-01 | 版本化服务模板 | 已验证 | `internal/modules/templates` + `service_templates` 表 | 持续回归 |
| TPL-02 | 配置分层 | 已验证 | `MergeConfigLayers` 来源追踪 + 生产保护字段禁止覆盖 | 持续回归 |
| TPL-03 | 发布快照与差异 | 已验证 | `ComputePlanDigest` + `deploy.sandbox` diff 渲染 + Web 懒加载 Diff 查看 PASS | 持续回归 |
| REL-01 | 发布单 | 已验证 | `internal/modules/releases` + API + Web 发起发布 PASS | 持续回归 |
| REL-02 | 发布预检 | 已验证 | `EvaluateBundle` 完整 7 步校验 + D01–D12 PASS | 持续回归 |
| REL-03 | 分批与互斥 | 已验证 | `batches` 顺序执行 + `resource_locks` 互斥 + M2 多副本验证 | 持续回归 |
| REL-04 | 执行状态与恢复 | 已验证 | 完整状态机 + `reconcile` 对账 + 乐观锁 + M2 断电/SIGKILL 接管 | 持续回归 |
| REL-05 | 健康验证 | 已验证 | `health` / `missing_metrics` 暂停语义 | 待真实 Prometheus 联调 |
| REL-06 | 按目标回退 | 已验证 | `RollbackTarget` 仅回退受影响目标 + Chrome E2E 实测 PASS | 持续回归 |
| RUN-01 | Kubernetes 首个部署器 | 待外部联调 | `plugins/deploy/kubernetes`（真实 `k8s.io/client-go` 隔离于插件内）`dryRun=All`/`Apply`/`Rollback` PASS | 待真实 K8s 测试集群联调 |
| RUN-02 | 工作负载视图 | 待外部联调 | `GET /api/v1/workloads/{targetId}` 读取 Deployment/Pods/Events/Logs（mock K8s API wire PASS） | 待真实 K8s 联调 |
| IAM-01 | 统一身份 | 已验证 | `local-pairing` 一次性配对 + **真实 OIDC Discovery/JWKS RS256 JWT 验签** (`internal/platform/identity/oidc.go`, `POST /api/v1/auth/oidc/exchange`) + 会话哈希与撤销 PASS | 待企业 IdP 实连 |
| IAM-02 | 资源级授权 | 已验证 | `internal/platform/authz` Casbin + 目标/工作区范围强校验 | 持续回归 |
| IAM-03 | 钉钉审批 | 待外部联调 | `plugins/approval/dingtalk` `Register()` 接线 + 协议契约测试 PASS | 待真实钉钉租户联调 |
| IAM-04 | 审批与执行绑定 | 已验证 | `internal/modules/approvals` 禁自批 + 绑定 `planDigest` + 旧审批失效 PASS | 持续回归 |
| IAM-05 | 机密引用 | 已验证 | `internal/platform/secrets` 仅允许 `env:`/`file:` + 日志/审计脱敏 | 持续回归 |
| IAM-06 | 变更时间线 | 已验证 | `internal/platform/audit` 追加式脱敏审计表与 API | 持续回归 |
| OBS-01 | 接入现有监控 | 待外部联调 | `plugins/observe/links` + `GET /api/v1/observe/health` Prometheus 查询与 Grafana 深链构建 PASS | 待真实监控源联调 |
| OBS-02 | 日志入口 | 待外部联调 | `GET /api/v1/observe/links` 按服务/目标/时间窗口生成深链 PASS | 待真实日志平台联调 |
| PLT-01 | 执行边界 | 已验证 | `ClaimNextJob` 租约与代次 + 控制端/执行端分离 + M2 多副本验证 | 持续回归 |
| PLT-02 | 平台可恢复性 | 已验证 | SQLite 在线备份 + PostgreSQL 16 `pg_dump`/`psql` 备份恢复模式双双实测 PASS | 持续回归 |
| PLT-03 | 连接器容错 | 已验证 | 回调去重 `external_events` + 幂等锁 + 跨副本事件续传 | 待外部渠道联调 |

## P1 核心扩展业务模块 · 双库（SQLite + PG16）验收清单

| 编号 | 模块与能力 | 状态 | 实现与验证证据 | 备注 |
| --- | --- | --- | --- | --- |
| OPS-01..06 | 主机资产清单、版本化作业模板与受控批量作业执行 | 已验证 | `internal/modules/ops` + `plugins/jobs/shell` + `/api/v1/{hosts,job-templates,job-runs}` + `tests/p1/p1_acceptance_test.go` (SQLite + PG16) PASS；含 `RESULT_UNKNOWN` 零自动重放与危险命令拦截 | SSH 远端主机实连待生产主机凭据 |
| RUN-04..06 | 主机部署器 `deploy.docker` / `deploy.systemd` / `deploy.pm2` | 已验证 | `plugins/deploy/{docker,systemd,pm2}` 实现完整 `ports.Deployer` (`Render`/`Diff`/`Preflight`/`Apply`/`Observe`/`Rollback`) + `tests/p1` 双库 PASS | 真实目标主机守护进程联调待目标环境 |
| DB-01..08 | 数据源管理、表白名单、只读脱敏 SQL 工作台、风险分级与审批绑定 SQL 工单 | 已验证 | `internal/modules/database` + `plugins/datasource/{sqlite_ds,postgres_ds}` + `/api/v1/{datasources,sql-tickets}` + `tests/p1` 在**真实 SQLite 与真实 PG16** 上验证：明文 DSN 拒绝、敏感列 `***MASKED***` 脱敏、非白名单表 403、`DROP`/无 `WHERE` `DELETE` 403、禁自批、审批执行真实更新并记录 `affectedRows` 与审计 | 生产数据库实连待凭据 |
| IAM-07 / IAM-10 | 临时授权、到期自动回收与应急破窗（强制事后复盘） | 已验证 | `internal/modules/access` + `/api/v1/temp-grants` + 后台回收循环 + `tests/p1` 双库 PASS（授权即生效、过期回收立即 403、应急破窗强制 `reviewNeeded=true` + 审计） | 持续回归 |
| IAM-11 | 飞书 OA 审批渠道插件 | 待外部联调 | `plugins/approval/feishu` + `TestP1_FeishuApprovalPlugin_HTTPAndHMAC` PASS（创建/查询/取消 + HMAC-SHA256 验签与篡改拦截） | 待真实企业飞书租户联调 |
| GW-01..03 / REL-08 | 网关域名/证书、金丝雀权重路由与 NGINX 配置渲染 | 已验证 | `internal/modules/gateway` + `/api/v1/gateway/{domains,routes,nginx-preview}` + `tests/p1` 双库 PASS | 真实边缘网关重载待目标环境 |
| CI-04..07 | 内置轻量流水线、构建运行与 SBOM/SHA-256 摘要校验 | 已验证 | `internal/modules/ci` + `/api/v1/pipelines` + `tests/p1` 双库 PASS | 持续回归 |
| REL-09 / REL-10 | 变更冻结窗检查与目标绑定漂移检测 | 已验证 | `internal/modules/ci` + `/api/v1/change-windows` + `/api/v1/drift/{targetId}` + `tests/p1` 双库 PASS | 持续回归 |
| CAT-06 | 全局权限过滤检索（跨服务/目标/主机/数据源/路由） | 已验证 | `internal/modules/ci::GlobalSearch` + `GET /api/v1/search` + `tests/p1` 验证管理员可见且未授权操作员零泄露 | 持续回归 |
| CAT-05 / IAM-09 / OBS-05 / PLT-05 / RUN-03 | P1 深度治理：资源依赖拓扑与影响面分析、多级会签审批策略链、告警聚合去重与维护静默、平台自监控指标、K8s HPA 冲突拦截 | 已验证 | `internal/modules/governance` + `0003_p1_depth.sql` + `tests/p1/p1_depth_test.go`（SQLite + PG16 双库 PASS）+ 原型 `web-p1-depth.html` + `LazyGovernancePanels.tsx` (4.03 kB) | 持续回归 |
| P1 UI / SDK | OpenAPI 3.1.1 + `@opsdock/sdk` + Web 懒加载按能力显隐 P1 面板 | 已验证 | `api/openapi.yaml` + `pnpm sdk:check` 零漂移 + `apps/web/src/LazyP1Panels.tsx` (6.73 KB 独立 chunk)，未启用 P1 插件时 `FactoryCalls==0` 且菜单自动隐藏 | 持续回归 |
