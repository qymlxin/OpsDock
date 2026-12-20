# 架构决策记录（ADR）

OpsDock 的核心技术与工程门禁均以不可变 ADR 归档于 `docs/decisions/`。

## ADR-0001：技术栈基线选型

- **服务端**：单一 Go 二进制（`cmd/opsdock`）、Chi v5、Goose 迁移、sqlc 代码生成、Casbin RBAC、零 CGO SQLite（`modernc.org/sqlite`）与 PostgreSQL 16（`pgx/v5`）。
- **契约层**：OpenAPI 3.1.1（`api/openapi.yaml`）自动生成 `@opsdock/sdk`，并由 CI 强制零漂移检测。
- **多端矩阵**：React 18 + Vite + TanStack Query（`apps/web`）、Tauri 2 桌面端（`apps/desktop`）、React Native 0.76 + Expo 52 移动端（`apps/mobile`），以及 VitePress 企业级官网与在线文档门户（`apps/docs`）。

## ADR-0002：UI 原型先行门禁

- **决策**：任何新增页面或重大交互改版必须先在 `docs/design/prototypes/` 产出零依赖可交互 HTML 原型并通过合理性评审，方可编写正式 UI 代码。
- **原因**：高风险运维控制面需要清晰、经过推演的防误操作摩擦设计（如 `PROD` 红标、禁自批、SQL 脱敏、高危命令拦截、移动端断网只读锁止）。
