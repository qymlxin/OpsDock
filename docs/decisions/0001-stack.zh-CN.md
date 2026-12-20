> **语言**: [English](0001-stack.md) | **简体中文**

# ADR-0001：OpsDock 技术栈与依赖基线

- 状态：已采纳（M0 起生效，随阶段增量更新）
- 日期：2026-12-20
- 对应验收：ARC-21、ARC-22、ARC-40

## 1. 决策背景

依据交接任务书 A5（`docs/opsdock-handoff/STACK.md`），OpsDock（运维坞）需要一套能够同时支撑本地单进程运行（SQLite）和服务端多副本扩展（PostgreSQL）、支持 Web / Tauri 2 / React Native 三端共享契约、且插件按需启停的统一工程基线。

## 2. 本机工具链实测版本

| 工具 | 实测版本 | 来源 |
| --- | --- | --- |
| OS / Arch | macOS (darwin/arm64) | 宿主机 |
| Go | `go1.24.0 darwin/arm64` | `/Users/qymlxin/.g/go/bin/go` |
| Node.js | `v22.22.0` | `/Users/qymlxin/.nvm/versions/node/v22.22.0/bin/node` |
| pnpm | `10.18.3` | `/Users/qymlxin/.node/node_global/bin/pnpm` |
| Rust / Cargo | `rustc 1.97.1` / `cargo 1.97.1` | `/Users/qymlxin/.cargo/bin/` |
| SQLite CLI | `3.51.0` | `/usr/bin/sqlite3` |
| PostgreSQL | `16.15 (Homebrew)` | `/opt/homebrew/opt/postgresql@16/bin/` |
| Docker | `28.5.1`（CLI 已安装，守护进程当前未启动） | `/usr/local/bin/docker` |
| Android SDK | `platform-tools`, `build-tools`, `platforms`, `emulator`, `system-images` | `~/Library/Android/sdk` |
| Xcode | 仅安装 CommandLineTools（无完整 Xcode，iOS 仅生成可构建工程） | `/Library/Developer/CommandLineTools` |

## 3. 已采纳的核心依赖（随阶段引入并锁定）

| 领域 | 依赖 | 引入阶段 | 选择依据与边界 |
| --- | --- | --- | --- |
| HTTP 路由 | `github.com/go-chi/chi/v5` | M0 | 轻量标准 `net/http` 兼容，仅用于 `internal/adapters/httpapi` |
| 配置解析 | `gopkg.in/yaml.v3` | M0 | YAML 文件解码，叠加 `OPSDOCK_` 环境变量与命令行覆盖 |
| SQLite 驱动 | `modernc.org/sqlite` | M0 | 纯 Go 无 CGO 交叉编译友好，仅用于 `internal/adapters/storage/sqlite` |
| PostgreSQL 驱动 | `github.com/jackc/pgx/v5` (`stdlib`) | M2 | `database/sql` 兼容，仅用于 `internal/adapters/storage/postgres` |
| 数据库迁移 | `github.com/pressly/goose/v3` | M0 | 内嵌 SQL 迁移，SQLite 与 PostgreSQL 各自维护独立迁移目录 |
| SQL 代码生成 | `sqlc` | M0 | 类型安全查询代码生成，SQLite / PostgreSQL 独立方言查询 |
| JSON Schema 2020-12 | `github.com/santhosh-tekuri/jsonschema/v6` | M0 | 物料模式与 `ReleaseBundle` 校验，支持 draft 2020-12 |
| 权限策略引擎 | `github.com/casbin/casbin/v2` | M0 | 统一授权适配器 + 资源范围/审批/任务身份强校验 |
| Kubernetes 客户端 | `k8s.io/client-go` | M6 | 严格隔离在 `plugins/deploy/kubernetes` 内部 |
| 前端与多端 | React, TypeScript strict, Vite, Tailwind, Radix UI, Lucide, TanStack, Zustand, RHF, Zod, `openapi-typescript`, Monaco (lazy), Tauri 2, React Native (Expo) | M3–M5 | 统一 OpenAPI 3.1 契约生成 SDK，按需加载专用编辑器 |

## 4. 明确排除的首次启动依赖

Redis、NATS、Kafka、Temporal、外部消息队列与独立 RPC 插件进程均不进入首次启动依赖。任务调度、租约、幂等、事务发件箱与事件流全部基于共享 SQL 存储（本地 SQLite / 服务端 PostgreSQL）实现。

## 5. 依赖方向约束与验证命令

- `internal/kernel` 不得导入 `internal/modules`、`internal/adapters`、`plugins`、`database/sql`、`chi`、`client-go`、`casbin` 或任何第三方业务/数据库驱动 SDK。
- `internal/modules` 不得导入 `internal/adapters`、`plugins` 或直接读取 `local`/`server` 运行配置分支。
- 验证命令：`go test -v -count=1 ./tests/arch/...`
