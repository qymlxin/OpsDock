> **语言**: [English](AGENTS.md) | **简体中文**

# OpsDock · AI & 协作者工程指南 (AGENTS.md)

在修改本仓库代码前，请务必阅读并遵守以下规范：

1. **开发原则总纲**：[`docs/development-principles.md`](docs/development-principles.md)
2. **UI 原型先行原则（强制）**：[`docs/decisions/0002-ui-prototype-first.zh-CN.md`](docs/decisions/0002-ui-prototype-first.zh-CN.md)
   - **任何涉及新增或重大修改 UI 页面（Web / Desktop / Mobile）的任务，必须先在 `docs/design/prototypes/` 产出/更新可交互原型并在 `docs/design/prototypes/rationality-review.md` 完成合理性验证，再进入正式编码。**
3. **双语国际化规范**：
   - **系统功能界面（Web / Desktop / Mobile）** 支持中英双语（`zh-CN` / `en-US`），**默认中文（`zh-CN`）**。
   - **README 与所有项目文档** 默认英文（`*.md`），并同步维护简体中文配套文档（`*.zh-CN.md`）。
3. **架构红线**：
   - 严禁破坏 `tests/arch/boundary_test.go`（`internal/kernel` 零业务/驱动依赖、`internal/modules` 零 `database/sql`/`chi`/`k8s.io/`、`plugins/` 零 `func init()`）。
   - 严禁修改或删除 `docs/opsdock-handoff/`。
4. **提交流程**：
   - 按功能模块清晰拆分为独立 Git 提交。
   - 提交前执行 `./scripts/check-codegen.sh` 验证 sqlc、OpenAPI SDK、Go、前端与桌面壳全量通过。
