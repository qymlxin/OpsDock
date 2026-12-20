# 插件 SDK 与零副作用契约

在 OpsDock 中，每一种物料类型、部署器、审批通道、数据源、云连接器及治理模块均为一等插件（`kernel.PluginContractV1`）。

## 核心接口（`internal/kernel`）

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

## 生命周期硬保证

1. **严禁 `func init()` 隐式注册**：`plugins/` 目录下禁止出现 `init()`，所有工厂必须在 `internal/bootstrap/` 中显式装配。
2. **DAG 依赖解析与冲突检测**：`kernel.Manager.Resolve()` 在启动前完成依赖拓扑排序、环路拦截、重名 ID 与物料类型归属冲突检测。
3. **禁用零副作用**：未出现在 `plugins.enabled` 中的插件绝不调用 `Factory.New()`（`FactoryCalls == 0`）。
4. **运行期排空停用（`ARC-05`）**：调用 `POST /api/v1/admin/plugins/{id}/drain` 执行 `Drain(ctx)`，停止派发新任务并递增集群配置代次，同时保留全部历史只读记录。

## 零内核改动扩展新连接器（`ARC-39`）

正如 `tests/m7/extensibility_test.go` 所证明，新增数据库、部署器、物料或审批连接器**无需改动 `internal/kernel/`、`approvals/` 或 `releases/` 任何一行代码**：

1. 在 `plugins/<kind>/<name>/` 下实现工厂并导出 `NewFactory() kernel.PluginFactory`。
2. 在 `internal/bootstrap/` 新增装配文件（重依赖加 `//go:build !opsdock_minimal`）。
3. 在分级版本功能清单（`edition`）登记其功能键与默认归属分级（`personal` / `team` / `enterprise`）。
4. 运行 `go test ./tests/arch/...` 确认零架构越界。
