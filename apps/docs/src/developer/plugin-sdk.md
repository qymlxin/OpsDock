# Plugin SDK & Zero-Side-Effect Contract

OpsDock treats every material type, deployer, approval provider, datasource, cloud connector, and governance module as a first-class plugin (`kernel.PluginContractV1`).

## Core Interfaces (`internal/kernel`)

```go
type PluginFactory interface {
    Descriptor() PluginDescriptor
    ValidateConfig(cfg map[string]any) error
    New(cfg map[string]any) (Plugin, error)
}

type Plugin interface {
    Register(ctx context.Context, host PluginHost) error
    Start(ctx context.Context) error
    Health(ctx context.Context) error
    Drain(ctx context.Context) error
    Stop(ctx context.Context) error
}
```

## Lifecycle Guarantees

1. **Explicit Registration Only**: Never put `func init()` inside `plugins/`. Wire new factories explicitly in `internal/bootstrap/`.
2. **DAG Resolution & Conflict Checks**: `kernel.Manager.Resolve()` validates declared dependencies, detects dependency cycles, checks duplicate plugin IDs and material-type ownership conflicts before any plugin starts.
3. **Zero Side Effects When Disabled**: If a plugin ID is absent from `plugins.enabled`, `Manager` never calls `Factory.New()` (`FactoryCalls == 0`).
4. **Graceful Drain (`ARC-05`)**: Calling `POST /api/v1/admin/plugins/{id}/drain` invokes `Drain(ctx)`, stops new dispatches, bumps the cluster config epoch, and preserves historical read access.

## Adding a New Connector Without Touching the Kernel (`ARC-39`)

As proven in `tests/m7/extensibility_test.go`, adding a brand-new database connector, deployer, material type, or approval channel requires **zero changes** to `internal/kernel/`, `internal/modules/approvals/`, or `internal/modules/releases/`:

1. Implement your plugin under `plugins/<kind>/<name>/` exporting `NewFactory() kernel.PluginFactory`.
2. Register the factory and optional HTTP routes in a new file under `internal/bootstrap/` (guard heavy SDKs with `//go:build !opsdock_minimal`).
3. Declare its feature key and minimum tier (`personal` | `team` | `enterprise`) in the Edition Feature Manifest so admins can toggle it dynamically.
4. Run `go test ./tests/arch/...` to confirm zero boundary violations.
