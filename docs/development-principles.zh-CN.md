> **语言**: [English](development-principles.md) | **简体中文**

# OpsDock · 开发原则与工程规范

> 本文件定义 OpsDock 长期演进必须遵守的研发红线与交付准则，适用于所有人类协作者与 AI 编程助手。

## 一、UI 原型先行原则（强制红线）

> **凡涉及新增 UI 页面、重大交互改版或新增前端/桌面/移动端工作流，必须先完成原型设计并验证交互与信息架构合理性，评审通过后再进入正式代码开发。**

具体执行流程（详见 [`ADR-0002`](decisions/0002-ui-prototype-first.md)）：

1. **原型设计与归档**：
   - 在编写任何 `apps/web`、`apps/desktop`、`apps/mobile`、`packages/ui` 业务代码前，先在 [`docs/design/prototypes/`](design/prototypes/README.md) 下产出零外部依赖的可交互 HTML 原型（或增量更新对应客户端原型）。
   - 原型必须真实体现：信息层级与工程密度、浅色/深色主题令牌、能力门控显隐（`/api/v1/capabilities`）、高风险防误操作摩擦（如生产红标、禁自批、脱敏标识、只读降级、离线锁止）。
2. **合理性评审记录**：
   - 在 [`docs/design/prototypes/rationality-review.md`](design/prototypes/rationality-review.md) 中逐项记录该页面的评审核对结果（布局效率、防误操作边界、能力门控、异常/降级/离线态）。
3. **开发与一致性验收**：
   - 正式实现完成后，前端界面必须与归档原型保持结构与安全边界一致，并补充对应的单测或 Playwright 浏览器截图证据。

## 二、双语国际化规范

- **系统功能界面（Web / Desktop / Mobile）**：支持简体中文（`zh-CN`）与英文（`en-US`），**默认语言为中文（`zh-CN`）**，通过统一词典与单测保证中英文键值 100% 对齐。
- **对外展示与项目文档**：`README.md` 及 `docs/` 下各文档默认使用**英文**（`*.md`），同时提供完整同步的简体中文版（`*.zh-CN.md`）并互相链接。

## 三、架构边界与轻内核原则

- **单向依赖红线**：`internal/kernel` 严禁依赖业务模块、存储驱动、HTTP 框架或外部 SDK；`internal/modules` 严禁引入 `database/sql`、`chi`、`sqlite`、`pgx`、`k8s.io/` 或按 `Config.Profile == "local"/"server"` 写业务分支（由 `tests/arch/boundary_test.go` 自动化阻断）。
- **插件零副作用禁用**：`plugins/` 下严禁使用 `func init()`；未启用的插件 `FactoryCalls` 必须恒为 `0`，不得建立连接或启动 goroutine。
- **K8s 隔离**：`k8s.io/` 仅允许存在于 `plugins/deploy/kubernetes/` 内。
- **精简版可裁剪**：可选集成与 P1 扩展装配文件使用 `//go:build !opsdock_minimal`，确保精简版体积与依赖最小化。

## 四、数据一致性、安全与契约先行原则

- **双存储同构**：所有核心与扩展持久化能力必须同时支持 SQLite（local）与 PostgreSQL 16（server），并通过双库契约测试。
- **契约先行与零漂移**：API 变更先更新 `api/openapi.yaml` 并重新生成 `@opsdock/sdk`，提交前必须通过 `./scripts/check-codegen.sh`（sqlc 零差异 + SDK 零漂移）。
- **零明文凭据与零自动重放**：数据源 DSN 与外部密钥仅接受 `env:` / `file:` 引用，日志与审计自动脱敏；非幂等操作出现 `RESULT_UNKNOWN` 严禁自动重放。
- **最终权限在服务端**：前端能力门控用于隐藏不可用入口，最终授权与审批摘要校验始终由 Go 服务端实时复核。

## 五、语义化版本号标准（SemVer 2.0.0）与兼容性契约

OpsDock 严格遵循 **SemVer 2.0.0**（`vMAJOR.MINOR.PATCH[-prerelease]`）并与 **Conventional Commits** 自动对齐：

| 级别 | 版本位 | 触发标准 | 升级兼容性承诺 |
| --- | --- | --- | --- |
| **一级大版本** | `vX.0.0` (`MAJOR`) | 破坏性 API / 插件 SDK / CLI / 数据库变更、移除已废弃能力，或首个 GA 生产正式版（`v1.0.0`） | 需阅读《升级迁移指南》，同大版本冻结主契约 |
| **二级特性版** | `vX.Y.0` (`MINOR`) | 向后兼容的功能新增、新插件/分级能力、现有模块新增选项与 UX 升级、纯增量数据库迁移、软废弃提示 | 平滑原地升级，不破坏既有客户端与已存数据 |
| **三级补丁版** | `vX.Y.Z` (`PATCH`) | 纯向后兼容的突发 Bug 修复、CVE 安全补丁、CI/打包修复、性能热修、文档纠错 | **零新功能、零新数据库迁移、零新必填配置** |

- **提交前缀映射**：`fix:` / `perf:` / `security:` / 打包 `ci:` → `PATCH`；`feat:` → `MINOR`；`feat!:` 或 `BREAKING CHANGE:` → `MAJOR`（自 `v1.0.0` 起严格生效）。
- **预发布与维护分支**：大版本正式切版前可发布 `vX.Y.0-rc.1` 验收；自 `v1.0.0` 起建立 `release/v1.0` 维护分支，确保突发补丁（`v1.0.1`）与 `main` 新特性完全解耦。
- **跨端与分级版兼容**：同一 `MAJOR` 下新服务端兼容旧 `MINOR` 客户端；`personal` / `team` / `enterprise` 分级版严格走插件化 + RBAC + `/api/v1/capabilities` 动态门控。
- **版本规划**：详见 [`docs/roadmap.zh-CN.md`](roadmap.zh-CN.md)（[English](roadmap.md)）。

## 六、小功能提交与大版本可用打包规范

- **严格执行小功能细粒度单独提交**：每完成一个独立小功能或单一层次（如原型设计、配置引擎、预设精简、端口契约、鉴权/认证、各数据库存储迁移、各模块接口、OpenAPI/SDK、双语词条、各前端面板、双库集成测试、Chrome E2E、文档更新）均须单独形成一次清晰、可独立编译的 Git 提交（Conventional Commits：`docs(design): ...`、`feat(<sub-feature>): ...`、`fix(<scope>): ...`、`refactor(<scope>): ...`、`test(<scope>): ...`、`ci(<scope>): ...`、`docs(<scope>): ...`），禁止将多个小功能合并进同一个笼统大提交。
- 每次提交前须运行对应测试与边界检查，确保仓库历史可追溯、可独立回退。
- 每完成一个可用大版本里程碑，须完成全量自验（`./scripts/check-codegen.sh`、Playwright E2E 及适用时的真实容器集成测试），随后推送并打语义化标签（`vX.Y.Z`）触发 GitHub Actions 全平台打包发布，确认 CI 与 Release 全绿。
- `docs/opsdock-handoff/` 原始交接规范为只读基线，任何时候不得篡改或删除。
