# 产品简介与核心理念

**One Core. Endless Possibilities. · 一个内核，无限可能。**

OpsDock（运维坞）是一款基于 Go、React、Tauri 2 与 React Native 构建的开源、插件化**企业级运维与发布控制面**。它解决了研发与运维团队长期面临的割裂难题：既能在个人笔记本上零外部依赖开箱即用，也能在生产集群上平滑扩展为多副本高可用平台，而无需维护两套完全不同的系统。

## 核心工程特性

| 核心原则 | OpsDock 工程落地方式 |
| --- | --- |
| **本地与集群同构** | 同一个 `opsdock` 二进制同时支持单机 SQLite WAL（`local`）与服务端 PostgreSQL 16 按 `--roles api,scheduler,worker` 独立水平扩容（`server`）。 |
| **零副作用插件微内核** | 所有业务与连接器均以显式插件工厂装配并经 DAG 依赖校验；未启用的插件恒保持 `FactoryCalls == 0`、零连接、零后台协程。 |
| **冻结发布契约** | 每次发布自动计算逐目标 `EffectiveBinding` 与确定性 SHA-256 `planDigest`；物料、覆盖、批次或目标修订任一变动均令旧审批失效（`APPROVAL_STALE`）。 |
| **纵深安全防误触** | 生产目标高对比 `PROD` 警示横幅、审批严格禁自批、SQL 敏感列自动 `***MASKED***`、`RESULT_UNKNOWN` 零自动重放，以及拦截高危命令的受控审计终端。 |
| **个人/团队/企业三级动态裁剪** | 单一二进制原生支持三大分级与单功能三态开关（`inherit` / `enabled` / `disabled`），支持运行期热更新功能清单 JSON。 |

## 四大终端共享同一契约，服务端拥有最终权威

Web（`apps/web`）、桌面端 Tauri 2（`apps/desktop`）、移动端 React Native（`apps/mobile`）与 CLI 共享同一份 OpenAPI 3.1.1 契约（`@opsdock/sdk`）与核心逻辑（`@opsdock/client-core`）：

- **Web 工作台**：五大分组能力门控导航、`⌘K` 全局命令面板、四步新手引导 + 一键演示数据填充、深浅双色与中英双语。
- **桌面端应用**：macOS（`.app`）、Linux（`.deb`）、Windows（`NSIS .exe`）原生安装包，支持本机私有 Sidecar 与远端零进程连接及跨实例 Epoch 隔离。
- **移动端伴侣**：面向值班查看与快速审批，内置手机回环地址阻断、离线只读锁止与后台恢复撤权锁屏。

::: tip 最终权限始终在服务端
前端导航按 `/api/v1/capabilities` 动态显隐，所有接口调用仍由 Go 服务端实时复核 Casbin 权限、工作区/目标边界、分级功能开关与审批 `planDigest`。
:::

## 下一步

- 前往 [五分钟快速上手](/zh/guide/quick-start) 立即启动体验。
- 查看 [个人 / 团队 / 企业分级与开关](/zh/guide/editions) 了解三级差异与热切换。
- 开发者可直接阅读 [系统架构与依赖边界红线](/zh/developer/architecture)。
