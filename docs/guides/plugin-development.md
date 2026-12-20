> **Language**: **English** | [简体中文](plugin-development.zh-CN.md)

# Plugin Development Guide (`opsdock.plugin/v1`)

Adding a new material provider, deployer, approval channel, CI connector, observability provider, or datasource driver must **never** modify `internal/kernel/`, `internal/modules/approvals/`, or `internal/modules/releases/`.

## Minimal Steps

1. Implement `kernel.PluginFactory` and `kernel.Plugin` under `plugins/<family>/<name>/plugin.go`.
2. **Zero `func init()` side effects**: do not create global connections, goroutines, or `init()` hooks inside `plugins/`.
3. Implement the focused port interface: `ports.MaterialProvider`, `ports.Deployer`, `ports.ApprovalProvider`, `ports.CIProvider`, `ports.ObservabilityProvider`, `ports.JobExecutor`, or `ports.SQLDriverExecutor`.
4. Register the factory explicitly in `internal/bootstrap/`.
5. Run boundary and extensibility regression tests:
   ```bash
   go test -v -count=1 ./tests/arch/... ./tests/m7/...
   ```

## Reference Examples (ARC-39 Zero Kernel Changes)

- `plugins/examples/db_example/plugin.go`
- `plugins/examples/deploy_example/plugin.go`
- `plugins/examples/material_example/plugin.go`
- `plugins/examples/approval_example/plugin.go`
