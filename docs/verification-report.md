# OpsDock · 首期验收与交付报告

> 对应交接任务书 `docs/opsdock-handoff/MILESTONES.md` B2 的 40 项架构验收与 28 项 P0 业务需求，以及「交付时必须回答」的 7 个问题。

## 一、交付时必须回答的 7 个问题

1. **通过同一个程序怎样在一台个人电脑上启动，又怎样在服务器上扩展成多副本？**  
   同一个 `cmd/opsdock` 二进制通过配置文件与 `--roles` 装配：
   - 个人电脑：`opsdock start --config configs/local.yaml`（单进程组合 `api,scheduler,worker`，SQLite WAL + 目录独占锁 + 一次性配对）。
   - 服务端多副本：`opsdock migrate --config configs/server.yaml`（advisory lock），随后分别启动 `--roles api`、`--roles scheduler`、`--roles worker` 连接到共享 PostgreSQL 16。已在 `tests/m2/multireplica_test.go` 用 **6 个真实操作系统进程** 实测通过。

2. **怎样增加、禁用和更新一个插件，如何证明它关闭后没有后台副作用？**  
   插件实现 `kernel.PluginFactory` 与 `kernel.Plugin`，在 `internal/bootstrap/` 显式登记，禁止 `func init()` 副作用（`tests/arch/boundary_test.go` 强制扫描）。禁用插件不会调用 `New()`（`FactoryCalls == 0`）、不建立连接、不启动后台任务；运行中停用走 `DrainPlugin` 排空并更新共享 `cluster_config` 代次，阻止新派单并保留历史记录（`ARC-04`、`ARC-05`、`ARC-39`）。

3. **同一变更怎样在三个端查看，谁拥有最终执行权限？**  
   `api/openapi.yaml` (OpenAPI 3.1.1) 生成 `@opsdock/sdk` 并与 `@opsdock/client-core` 一起被 Web（`apps/web`）、Tauri 2 桌面端（`apps/desktop`）和移动端（`apps/mobile`）共享，读取同一份 `releaseId`、`planDigest` 与能力集合。**最终执行权限始终在 Go 服务端**：请求经过 Casbin + 工作区/项目/目标范围 + 审批摘要绑定的 `kernel.EnforceAuthz` 实时复核。

4. **外部操作已生效但进程异常退出时，怎样识别结果并避免重复执行？**  
   任务使用稳定 `operationId`、DB 时钟租约与单调递增 `claim_generation`（fencing token）。执行器重接管（`attempts > 1`）时先调用 `Deployer.Observe(opID)` 对账；已证实成功的步骤直接记录结果而不重跑；旧代次迟到写回被 DB `WHERE claim_generation=?` 拒绝；非幂等结果未知的步骤进入 `result_unknown` 并暂停，**自动重放次数为零**（`ARC-10`、`ARC-30`、`ARC-33`）。

5. **哪些流程实际跑过，哪些只通过契约测试，哪些还要联调，证据在哪里？**  
   - **已实跑验证**：M0 离线闭环与重启恢复、M1 双目标沙箱发布/失败回退/审批失效/D01–D12 全部 12 项契约向量、M2 SQLite+PG16 双存储契约同测与 6 进程多副本、M3 OpenAPI SDK 零漂移与 Web 同源构建、M4 macOS arm64 Rust sidecar 生命周期与实例隔离、M7 备份恢复模式与 4 插件零内核改动回归。
   - **已通过协议契约测试 / 待外部联调**：M6 Jenkins CI、钉钉 OA、Kubernetes `client-go`、Prometheus/Grafana（已用本地 mock HTTP/k8s REST 服务器验证线协议与安全边界，缺乏企业正式租户凭据，故如实标为「待外部联调」）。M5 移动端核心控制器已通过 TS/Vitest 测试，真机/模拟器 UI 验收待启动 AVD 与完整 Xcode。
   - 证据路径：`tests/{arch,m0,m1,storage,m2,m3,m6,m7}/`、`docs/evidence/m7/benchmark-arc20.txt`、`docs/implementation-status.md`。

6. **新增一个物料或连接器改动了哪些文件，怎样证明内核、审批和发布状态机没有新增类型分支？**  
   `ARC-39` 独立提交 `1efb993` 一次性新增 4 类离线插件（数据库 `example.db`、部署器 `example.deployer`、物料 `example.material`、审批渠道 `example.approval`）。`git diff --name-only HEAD~1` 仅包含以下 6 个文件：
   - `internal/bootstrap/m7_example_plugins.go`
   - `plugins/examples/approval_example/plugin.go`
   - `plugins/examples/db_example/plugin.go`
   - `plugins/examples/deploy_example/plugin.go`
   - `plugins/examples/material_example/plugin.go`
   - `tests/m7/extensibility_test.go`  
   **`internal/kernel/`、`internal/modules/approvals/`、`internal/modules/releases/` 零改动。**

7. **哪项物料发生变化、哪些目标受影响、旧授权为何失效、回退后怎样确认现场？**  
   `ReleasePlan` 为每个目标展开 `EffectiveBinding` 与 `changedRoles`，对批次顺序、版本、摘要、覆盖、模板、策略、目标 `bindingRevision` 计算确定性 `planDigest`；任何实质变化产生新 `planDigest`，旧审批匹配失败返回 `APPROVAL_STALE`；回退仅作用于受影响目标，完成后回写实际版本与健康证据并记录时间线事件（`D01`–`D12`、`TestM1_DualTargetSandboxFailureRollbackApprovalInvalidationAndDrain`）。

## 二、ARC-20 轻量化与多副本基准实测（本机实测）

完整原始输出见 [`docs/evidence/m7/benchmark-arc20.txt`](evidence/m7/benchmark-arc20.txt)：

| 指标 | 实测值 | 说明 |
| --- | --- | --- |
| 环境 | Darwin 25.6.0 arm64 / 10 cores / 24 GiB RAM / Go 1.26.0 | 本机实测 |
| 标准二进制 `bin/opsdock` | **76 MB** | 含 `k8s.io/client-go`、`pgx`、`sqlite`、`casbin` 及全部内置插件 |
| 精简二进制 `bin/opsdock-minimal` (`-tags opsdock_minimal`) | **21 MB** | 排除 K8s、PG 驱动及可选集成，体积下降 **72%** |
| Web 前端产物 `apps/web/dist` | **228 KB**（gzip JS 70.24 KB） | 不含首屏 Monaco |
| `m0-local.yaml` 冷启动 / 空闲 RSS | **44 ms / 40,368 KB** | SQLite + 4 核心插件 |
| `local.yaml` 冷启动 / 空闲 RSS | **40 ms / 39,728 KB** | SQLite + 13 演练插件 |
| 6 进程多副本套件耗时（PG16） | **3.37 s** | 2 API + 2 Scheduler + 2 Worker + 1 不兼容 Worker |
| 并发重复副作用次数 | **0** | 同键并发仅生成 1 单；定时唯一约束仅触发 1 单 |

## 三、待外部联调清单（诚实披露）

- `ARC-16` / `ARC-36`：移动端核心业务控制器已验证；待 Android AVD 模拟器与完整 Xcode 环境完成真机/模拟器原生 UI 联调。
- `ARC-17` / `ARC-18` / `ARC-37` / `ARC-38` / `CI-01..02` / `RUN-01..02` / `IAM-03` / `OBS-01..02`：Jenkins、钉钉 OA、Kubernetes (`client-go`)、Prometheus/Grafana 均已完成真实协议客户端及本地 mock 契约测试，待获取授权测试租户凭据后进行外部联调。
- `ARC-14` Windows / Linux 桌面安装包：macOS arm64 已验证，其他桌面系统待在对应平台编译验证。
