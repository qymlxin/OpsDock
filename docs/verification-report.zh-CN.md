> **语言**: [English](verification-report.md) | **简体中文**

# OpsDock · 首期与 P1 验收交付报告

> 对应交接任务书 `docs/opsdock-handoff/MILESTONES.md` B2 的 40 项架构验收与 28 项 P0 业务需求、`PRODUCT.md` P1 核心扩展模块，以及「交付时必须回答」的 7 个问题。

## 一、交付时必须回答的 7 个问题

1. **通过同一个程序怎样在一台个人电脑上启动，又怎样在服务器上扩展成多副本？**  
   同一个 `cmd/opsdock` 二进制通过配置文件与 `--roles` 装配：
   - 个人电脑：`opsdock start --config configs/local.yaml`（或启用全部 P1 扩展的 `configs/p1-full.yaml`；单进程组合 `api,scheduler,worker`，SQLite WAL + 目录独占锁 + 一次性配对）。
   - 服务端多副本：`opsdock migrate --config configs/server.yaml`（advisory lock），随后分别启动 `--roles api`、`--roles scheduler`、`--roles worker` 连接到共享 PostgreSQL 16。已在 `tests/m2/multireplica_test.go` 用 **6 个真实操作系统进程** 实测通过。

2. **怎样增加、禁用和更新一个插件，如何证明它关闭后没有后台副作用？**  
   插件实现 `kernel.PluginFactory` 与 `kernel.Plugin`，在 `internal/bootstrap/` 显式登记，禁止 `func init()` 副作用（`tests/arch/boundary_test.go` 强制扫描）。禁用插件不会调用 `New()`（`FactoryCalls == 0`，已在 `TestARC04` 和 `TestP1_DisabledPluginsHaveZeroFactoryCalls` 验证全部核心与 P1 插件）、不建立连接、不启动后台任务；运行中停用走 `DrainPlugin` 排空并更新共享 `cluster_config` 代次，阻止新派单并保留历史记录（`ARC-04`、`ARC-05`、`ARC-39`）。

3. **同一变更怎样在三个端查看，谁拥有最终执行权限？**  
   `api/openapi.yaml` (OpenAPI 3.1.1) 生成 `@opsdock/sdk` 并与 `@opsdock/client-core` 一起被 Web（`apps/web`）、Tauri 2 桌面端（`apps/desktop`）和 React Native/Expo 移动端（`apps/mobile`）共享，读取同一份 `releaseId`、`planDigest` 与能力集合。**最终执行权限始终在 Go 服务端**：请求经过 Casbin + 工作区/项目/目标范围 + 临时授权动态规则 + 审批摘要绑定的 `kernel.EnforceAuthz` 实时复核。

4. **外部操作已生效但进程异常退出时，怎样识别结果并避免重复执行？**  
   任务使用稳定 `operationId`、DB 时钟租约与单调递增 `claim_generation`（fencing token）。执行器重接管（`attempts > 1`）时先调用 `Deployer.Observe(opID)` 对账；已证实成功的步骤直接记录结果而不重跑（`tests/m2` 断言外部受理次数恒等于 1）；旧代次迟到写回被 DB `WHERE claim_generation=?` 拒绝；非幂等结果未知的步骤进入 `result_unknown` 并暂停，**自动重放次数为零**（`ARC-10`、`ARC-30`、`ARC-33`、`OPS-06`）。

5. **哪些流程实际跑过，哪些只通过契约测试，哪些还要联调，证据在哪里？**  
   - **已实跑验证**：
     - M0 离线闭环与重启恢复；M1 双目标沙箱发布/失败回退/审批失效/D01–D12 全部 12 项契约向量；
     - M2 SQLite+PG16 双存储契约同测、6 进程多副本（含过期游标 `reload_required`、外部仅受理 1 次、旧插件零误领）；
     - M3 OpenAPI SDK 零漂移、Web 懒加载分包（`LazyDiffViewer`、`LazyP1Panels`）、**真实 Google Chrome Playwright E2E** 与 3 张实景截图 (`docs/evidence/m3/*.png`)；
     - M4 真实 Tauri 2 macOS arm64 桌面应用打包 (`OpsDock.app` 85.79 MiB) 与 4/4 Rust 单测 + 实例隔离测试；
     - M5 真实 React Native 0.76 + Expo 52 界面代码、Vitest 3/3 与真实 Android Hermes 产物导出 (`index-*.hbc` 1.58 MB)；
     - M7 SQLite 在线备份 + **真实 PostgreSQL 16 `pg_dump`/`psql` 备份恢复模式**、4 插件零内核改动回归；
     - **P1 全量核心与深度治理 + P2 全部模块（`v0.2.0` – `v0.4.0`）+ P3 边缘/自愈/IaC/容灾/多网关（`v0.5.0`）+ 生产容器/Helm/全平台桌面发布（`v0.6.1`）+ 附录 A 100% 全生态闭环（`v0.7.0`）+ Web 体验/新手引导/`⌘K` 命令面板改版（`v0.8.0`）均已在 SQLite 与真实 PostgreSQL 16 双库实跑 PASS**（11 个 Go 测试包全绿），本机 Docker **7/7 真实容器端到端实跑 PASS**，真实 Chrome Playwright E2E **2/2 PASS（含新手引导、一键填充演示数据、`PROD` 守卫横幅、`⌘K` 命令面板与 `en-US` 零中文残留断言）**，且 GitHub Actions 全平台发布流水线已覆盖 macOS `.app`、Linux `.deb`、Windows `NSIS .exe` 及 GHCR 多架构容器镜像！
   - **已通过协议契约测试 / 待外部联调**：
     - OIDC Discovery/JWKS RS256 JWT（本地 mock OIDC IdP 实跑 PASS）、M6 Jenkins CI、钉钉 OA、飞书 OA（`approval.feishu`）、Kubernetes `client-go`、Prometheus/Grafana（已用本地 mock HTTP/k8s REST 服务器验证线协议、HMAC 验签与安全边界，缺乏企业正式租户凭据，故如实标为「待外部联调」）。
     - 移动端已完成 Expo Android Hermes 产物导出与控制器测试，真机/AVD 模拟器及完整 Xcode iOS 构建待目标环境联调。
   - **证据路径**：`tests/{arch,m0,m1,storage,m2,m3,m6,m7,p1}/`、`docs/evidence/m3/*.png`、`docs/evidence/m7/benchmark-arc20.txt`、`apps/desktop/src-tauri/target/release/bundle/macos/OpsDock.app`、`docs/implementation-status.md`。

6. **新增一个物料或连接器改动了哪些文件，怎样证明内核、审批和发布状态机没有新增类型分支？**  
   `ARC-39` 独立提交 `1efb993` 一次性新增 4 类离线插件（数据库 `example.db`、部署器 `example.deployer`、物料 `example.material`、审批渠道 `example.approval`）。`git diff --name-only HEAD~1` 仅包含 6 个插件及测试文件，**`internal/kernel/`、`internal/modules/approvals/`、`internal/modules/releases/` 零改动**；后续 P1 新增 7 个插件（`job.shell`、`deploy.docker`、`deploy.systemd`、`deploy.pm2`、`datasource.sqlite`、`datasource.postgres`、`approval.feishu`）同样严格遵循无 `init()` 与零内核入侵边界（`tests/arch/boundary_test.go` 持续通过）。

7. **哪项物料发生变化、哪些目标受影响、旧授权为何失效、回退后怎样确认现场？**  
   `ReleasePlan` 为每个目标展开 `EffectiveBinding` 与 `changedRoles`，对批次顺序、版本、摘要、覆盖、模板、策略、目标 `bindingRevision` 计算确定性 `planDigest`；任何实质变化产生新 `planDigest`，旧审批匹配失败返回 `APPROVAL_STALE`；回退仅作用于受影响目标，完成后回写实际版本与健康证据并记录时间线事件（`D01`–`D12`、`TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain`、Playwright 实景截图 `rollback-timeline.png`）。

## 二、ARC-20 轻量化与多副本基准实测（本机实测）

完整原始输出见 [`docs/evidence/m7/benchmark-arc20.txt`](evidence/m7/benchmark-arc20.txt)：

| 指标 | 实测值 | 说明 |
| --- | --- | --- |
| 环境 | Darwin 25.6.0 arm64 / 10 cores / 24 GiB RAM / Go 1.26.0 | 本机实测 |
| 标准二进制 `bin/opsdock` | **77 MB** | 含 `k8s.io/client-go`、`pgx`、`sqlite`、`casbin` 及全部 M0–M7 + P1 插件 |
| 精简二进制 `bin/opsdock-minimal` (`-tags opsdock_minimal`) | **22 MB** | 排除 K8s、PG 驱动及可选集成/P1 模块，体积下降 **71%** |
| Web 前端产物 `apps/web/dist` | **304 KB**（首屏 gzip JS 84.85 KB） | 含独立懒加载块 `LazyDiffViewer` (0.43 KB) 与 `LazyP1Panels` (6.73 KB) |
| Tauri 2 桌面安装包 `OpsDock.app` | **85.79 MiB** | macOS arm64 原生应用 + 内嵌 Go sidecar |
| Expo Android 产物 `index-*.hbc` | **1.58 MB** | 547 模块 Hermes 字节码包 |
| `m0-local.yaml` 冷启动 / 空闲 RSS | **61 ms / 40,080 KB** | SQLite + 4 核心插件 |
| `local.yaml` 冷启动 / 空闲 RSS | **42 ms / 40,192 KB** | SQLite + 13 演练插件（P1 插件禁用且 `FactoryCalls == 0`） |
| 6 进程多副本套件耗时（PG16） | **3.34 s** | 2 API + 2 Scheduler + 2 Worker + 1 不兼容 Worker |
| 并发重复副作用次数 | **0** | 同键并发仅生成 1 单；定时唯一约束仅触发 1 单；外部受理次数恒为 1 |

## 三、待外部联调清单（诚实披露）

- `ARC-16` / `ARC-36`：移动端已完成 React Native/Expo 真实界面、控制器单测与 Android Hermes 导出；待 Android AVD 模拟器与完整 Xcode 环境完成真机/模拟器原生运行验收。
- `ARC-17` / `ARC-18` / `ARC-37` / `ARC-38` / `CI-01..02` / `RUN-01..02` / `IAM-03` / `IAM-11` / `OBS-01..02`：OIDC IdP、Jenkins、钉钉 OA、飞书 OA、Kubernetes (`client-go`)、Prometheus/Grafana 均已完成真实协议客户端、HTTP 路由接线及本地 mock 契约测试，待获取授权测试租户凭据后进行外部联调。
- `ARC-14` Windows / Linux 桌面安装包：macOS arm64 `OpsDock.app` 已验证，其他桌面系统待在对应平台编译验证。
