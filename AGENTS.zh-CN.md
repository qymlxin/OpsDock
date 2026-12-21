> **语言**: [English](AGENTS.md) | **简体中文**

# OpsDock · AI & 协作者工程指南 (AGENTS.md)

在修改本仓库代码前，请务必阅读并遵守以下规范：

1. **开发原则总纲**：[`docs/development-principles.md`](docs/development-principles.md)
2. **UI 原型先行原则（强制）**：[`docs/decisions/0002-ui-prototype-first.zh-CN.md`](docs/decisions/0002-ui-prototype-first.zh-CN.md)
   - **任何涉及新增或重大修改 UI 页面（Web / Desktop / Mobile）的任务，必须先在 `docs/design/prototypes/` 产出/更新可交互原型并在 `docs/design/prototypes/rationality-review.md` 完成合理性验证，再进入正式编码。**
3. **双语国际化规范**：
   - **系统功能界面（Web / Desktop / Mobile）** 支持中英双语（`zh-CN` / `en-US`），**默认中文（`zh-CN`）**。
   - **README 与所有项目文档** 默认英文（`*.md`），并同步维护简体中文配套文档（`*.zh-CN.md`）。
4. **架构红线**：
   - 严禁破坏 `tests/arch/boundary_test.go`（`internal/kernel` 零业务/驱动依赖、`internal/modules` 零 `database/sql`/`chi`/`k8s.io/`、`plugins/` 零 `func init()`）。
   - 严禁修改或删除 `docs/opsdock-handoff/`。
5. **SemVer 2.0.0 版本规范、小功能提交与大版本打包规范**：
   - 严格遵守 SemVer 2.0.0 升级标准（三级 `PATCH` 仅限突发 Bug/安全/打包修复且零新功能零新迁移；二级 `MINOR` 负责向后兼容的新功能与分级能力演进；一级 `MAJOR` 用于 `v1.0.0` GA 契约冻结及破坏性架构升级），版本路线图见 [`docs/roadmap.zh-CN.md`](docs/roadmap.zh-CN.md)。
   - **严格按单个小功能/单层细粒度提交**：每完成一个独立小功能或单一层次即单独做一次可编译的 Git 提交（例如原型设计、配置引擎、预设简化、端口契约、鉴权引擎、SQLite/PG 存储、各业务 API、OpenAPI/SDK、国际化、各前端面板、集成测试、E2E、文档均各自独立提交），使用 Conventional Commits（`docs(design)`、`feat(<sub-feature>)`、`fix(<scope>)`、`refactor(<scope>)`、`test(<scope>)`、`ci(<scope>)`、`docs(<scope>)`），避免将多个小功能打包进单个大提交。
   - 推送前执行 `./scripts/check-codegen.sh`（及对应真实容器/E2E 验证）确保 sqlc、OpenAPI SDK、Go、前端与桌面壳全量通过。
   - 每完成一个可用大版本里程碑，及时打语义化标签（`vX.Y.Z`）触发 GitHub Actions 全平台打包发布，并确认 CI 与 Release 全绿。
