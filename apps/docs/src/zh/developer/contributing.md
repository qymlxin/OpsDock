# SemVer 2.0.0、开发原则与贡献指南

所有人类协作者与 AI 助手均须遵守 `AGENTS.zh-CN.md` 与 `docs/development-principles.zh-CN.md` 中的工程准则。

## 一、UI 原型先行原则（`ADR-0002` 强制门禁）

凡新增或重大改版任何 Web / 桌面 / 移动 / 官网 UI 页面，必须先：
1. 在 `docs/design/prototypes/` 产出零外部依赖的可交互 HTML 原型；
2. 生成 Chrome 预览图至 `docs/design/prototypes/previews/`；
3. 在 `docs/design/prototypes/rationality-review.zh-CN.md` 记录布局效率、防误操作边界与双语核验结论，随后再进入正式编码。

## 二、SemVer 2.0.0 版本规范与提交映射

| 级别 | 标签格式 | 触发标准 | 升级兼容承诺 |
| --- | --- | --- | --- |
| **一级大版本 (`MAJOR`)** | `vX.0.0` | 破坏性 API / 插件 SDK / CLI / DB 变更或 `v1.0.0` GA 冻结 | 附完整升级迁移指南 |
| **二级特性版 (`MINOR`)** | `vX.Y.0` | 向后兼容的新功能、分级能力、UX 升级与纯增量 DB 迁移 | 平滑原地升级 |
| **三级补丁版 (`PATCH`)** | `vX.Y.Z` | 突发 Bug 修复、CVE 安全补丁与 CI/打包热修 | **零新功能、零新数据库迁移** |

提交前缀映射：`fix:` / `perf:` / `security:` → `PATCH`；`feat:` → `MINOR`；`feat!:` / `BREAKING CHANGE:` → `MAJOR`。

## 三、推送前必跑校验

```bash
./scripts/check-codegen.sh             # sqlc + SDK 零漂移 + 13 个 Go 测试包 + 前端 + Rust 4/4
pnpm --filter @opsdock/web e2e         # 真实 Chrome Playwright 全流程 E2E
pnpm docs:build                        # 验证官网与 VitePress 文档站无死链零报错构建
```
