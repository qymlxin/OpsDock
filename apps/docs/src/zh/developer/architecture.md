# 系统架构与依赖边界红线

OpsDock 采用**严格单向依赖微内核架构**，由 `tests/arch/boundary_test.go` 在每次 CI 与提交检查中自动化守卫。

## 分层依赖视图

```text
cmd/opsdock (CLI 与守护进程入口)
  └── internal/bootstrap (显式插件装配，严禁 plugins/ 中出现 init())
        ├── internal/adapters/httpapi (Chi v5、安全响应头、令牌桶限流、分级门控)
        ├── internal/adapters/storage/{sqlite,postgres} (Goose v1-v8 + sqlcgen)
        ├── internal/platform/{authz,audit,capabilities,identity,secrets}
        ├── internal/modules/{catalog,materials,templates,approvals,releases,
        │                     ops,database,access,gateway,ci,governance,
        │                     insights,cloudops,opsgov,edgeauto,ecosystem,
        │                     edition,rbacconsole}
        ├── plugins/{materials,deploy,approval,datasource,jobs,ci,cloud,observe}/*
        └── internal/kernel (零业务、零存储驱动、零 HTTP、零 k8s.io 依赖！)
```

## 不可逾越的架构红线（`ARC-02` / `ARC-22`）

1. **纯净微内核（`internal/kernel`）**：严禁引入业务模块、`database/sql`、`chi`、`pgx`、`sqlite` 或 `k8s.io/`。
2. **纯净领域模块（`internal/modules`）**：严禁引入 `database/sql`、`chi`、存储驱动或 `k8s.io/`，且**严禁按 `Config.Profile == "local"/"server"` 编写业务分支**；模块仅依赖 `internal/ports` 接口。
3. **Kubernetes 依赖隔离**：`k8s.io/` 客户端依赖严格限制在 `plugins/deploy/kubernetes/` 目录内。
4. **插件零副作用禁用**：`plugins/` 禁止 `func init()`；未启用插件不会触发 `New()`（`FactoryCalls == 0`），零连接、零后台协程。
5. **精简编译裁剪（`opsdock_minimal`）**：可选模块使用 `//go:build !opsdock_minimal`，将二进制体积从 77 MB 压缩至 **22 MB**（缩小 71%）。

## 双存储同构契约

SQLite 与 PostgreSQL 16 均完整实现同一套 `internal/ports` 接口与 Goose v1–v8 迁移，并由 `tests/{storage,p1,p2,p3,v09,v10}` 双库契约测试持续交叉校验。
