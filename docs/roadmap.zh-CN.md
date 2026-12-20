> **语言**: [English](roadmap.md) | **简体中文**

# OpsDock · 版本规范与产品路线图

> OpsDock 严格遵循 **SemVer 2.0.0**（`vMAJOR.MINOR.PATCH`）。本路线图聚焦一级（`MAJOR`）与二级（`MINOR`）版本规划；三级补丁版（`PATCH`）专用于突发 Bug 修复、安全补丁与 CI/打包热修（保证零新功能、零新数据库迁移）。

## 已发布基线（`v0.1.0` – `v0.8.0`）

- **`v0.1.0` – `v0.1.1`**：M0–M7 核心控制面 + P1 核心业务模块（SQLite + PG16、Web/Desktop/Mobile、OIDC、中英双语与 UI 原型归档）。
- **`v0.2.0` – `v0.5.0`**：P1 深度治理、P2 效能/Redis/多云 FinOps/运维治理深化、P3 边缘节点/受控自愈/IaC/容灾/多网关迁移。
- **`v0.6.1`**：生产级多架构 Docker（GHCR）、Kubernetes Helm Chart 与全平台 Tauri 2 桌面安装包（macOS `.app`、Linux `.deb`、Windows `NSIS .exe`）。
- **`v0.7.0`**：`PRODUCT.md` 附录 A 100% 全生态闭环（SLO 错误预算、事件复盘与脱敏链路、MQ 受控重放、DB 恢复演练/多方言/RLS、Nacos/GitOps、OS 补丁、CI 配额、凭据轮换与带痕审计导出）。
- **`v0.8.0`**：Web 体验与新手引导全面改版（五大分组侧边栏、`⌘K` 命令面板、四步新手引导 + 一键演示数据填充、`PROD` 守卫横幅、统一空状态与 `en-US` 零中文残留）。

---

## 冲刺 `v1.0.0` 正式生产版（GA）路线

### `v0.9.0` — 个人 / 团队 / 企业分级版本体系、动态功能清单开关与 Pre-GA 安全加固
- **插件化三级分级引擎（`Personal` / `Team` / `Enterprise`）**：
  - 提供三大官方预设配置（`configs/editions/{personal,team,enterprise}.yaml`）与 `opsdock edition show` CLI 命令。
  - 双库持久化可热更新的 **版本功能清单与开关控制面**（Goose v7 SQLite + PG16）：支持在运行期灵活切换分级版本、按单功能独立覆写开关（`inherit` / `enabled` / `disabled`）、通过 JSON 导入/导出动态调整各版本功能清单；全程受 RBAC（`admin.edition.read` / `admin.edition.write`）与审计保护，实时联动 `/api/v1/capabilities` 与服务端路由强制门控（禁用即返回 `403 CAPABILITY_DISABLED`）。
- **架构整洁性重构**：
  - 拆分重构 `apps/web/src/App.tsx`（抽离 `LoginView` 等内聚组件），持续保持 `tests/arch/boundary_test.go` 零越界。
- **Pre-GA 安全与生产就绪加固**：
  - 全接口令牌桶限流（`429 RATE_LIMITED`）、标准安全响应头，以及 `/api/v1/system/readiness-report` 生产就绪度自检评分卡。

### `v0.10.0` — 可视化 RBAC 权限矩阵、受控审计运维控制台与生产运维手册
- **可视化 RBAC 角色与绑定管理**：
  - 双库持久化角色定义与主体绑定（Goose v8 SQLite + PG16）并与 Casbin 引擎实时同步（内置 `owner` / `release_manager` / `operator` / `approver` / `auditor` / `viewer` 角色）+ 交互式有效权限模拟器。
- **受控留痕运维控制台**：
  - 受控命令会话与实时日志回放，内置高危命令阻断护栏（`rm -rf /`、`mkfs`、`dd if=` 等）、目标级 RBAC 复核与不可篡改会话审计记录。
- **生产运维指南补齐**：
  - 中英双语《原地升级与回滚手册》《分级版本与开关管理指南》《生产安全自检清单》。

### `v1.0.0-rc.1` → `v1.0.0`（首个正式生产可用大版本 · GA）
- **全量认证级大测试**：
  - `./scripts/check-codegen.sh` + SQLite & PG16 全量双库回归 + 本机 7 真实 Docker 容器集成实测 + 真实 Chrome 全旅程 Playwright E2E（覆盖 `Personal` / `Team` / `Enterprise` 实时切换、功能开关、RBAC 矩阵、审计控制台与双语零残留）+ 全预设配置文件 CLI 冒烟 + 本地 `./scripts/release.sh` 安装包校验。
- **契约冻结与 LTS 维护分支**：
  - 正式冻结 OpenAPI `v1`、Go Plugin SDK `v1`、YAML 配置与增量数据库迁移兼容承诺；补齐双语 `CHANGELOG.md`，发布 `v1.0.0` 全平台正式版并创建 `release/v1.0` 维护分支。

---

## GA 后持续演进（`v1.1.0` – `v2.0.0`）

| 版本 | 主题 | 核心能力规划 |
| --- | --- | --- |
| **`v1.1.0`** | 企业多租户与策略引擎 | 组织/团队资源配额、SAML 2.0 / LDAP / AD 组织同步、可插拔 CEL/OPA 审批策略规则 |
| **`v1.2.0`** | 实时交互运维与可观测闭环 | WebSocket 实时终端（含审计录屏）、容器实时日志流、基于拓扑与链路的根因关联视图 |
| **`v1.3.0`** | 进程外开放插件生态 | gRPC 进程外插件协议（无需重编主二进制即可加载社区插件）、签名插件索引与 `opsdock plugin` CLI |
| **`v1.4.0`** | 安全护栏 AI 运维副驾驶 | 基于 Diff / SLO / 拓扑的只读风险解读与 Runbook 建议；严守零静默变更、全写操作人工审批红线 |
| **`v2.0.0`** | 多控制面联邦与下代契约 | 跨地域弱网自治多控制面联邦、Plugin Protocol v2、集中清理 `v1.x` 废弃旧接口与配置包袱 |
