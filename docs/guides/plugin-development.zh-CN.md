> **语言**: [English](plugin-development.md) | **简体中文**

# 插件开发指南（`opsdock.plugin/v1`）

新增同类插件不得修改 `internal/kernel/`、`internal/modules/approvals/` 或 `internal/modules/releases/`。

## 最小步骤

1. 在 `plugins/<family>/<name>/plugin.go` 实现 `kernel.PluginFactory` 与 `kernel.Plugin` 接口。
2. 禁止在插件内编写 `func init()` 副作用、全局连接或后台协程。
3. 实现对应专业小接口：`ports.MaterialProvider`、`ports.Deployer`、`ports.ApprovalProvider`、`ports.CIProvider`、`ports.ObservabilityProvider` 或 `ports.DataSourceProvider`。
4. 在装配层（`internal/bootstrap/`）显式登记工厂。
5. 运行回归验证：
   ```bash
   go test -v -count=1 ./tests/arch/... ./tests/m7/...
   ```

## 参考样例（ARC-39 零内核改动）

- `plugins/examples/db_example/plugin.go`
- `plugins/examples/deploy_example/plugin.go`
- `plugins/examples/material_example/plugin.go`
- `plugins/examples/approval_example/plugin.go`
