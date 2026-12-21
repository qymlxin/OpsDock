> **语言**: [English](README.md) | **简体中文**

# OpsDock · UI 原型设计归档库

> 本目录归档 OpsDock 全部客户端（Web 工作台 P0/P1、Desktop Tauri 2 桌面壳、Mobile React Native 移动端）的高保真可交互 HTML 原型与界面合理性评审结论。  
> 自 [`docs/development-principles.md`](../development-principles.md) 与 [`ADR-0002`](../decisions/0002-ui-prototype-first.md) 生效起，**所有新增或重大改版的 UI 页面均须先在本目录产出原型并通过合理性评审后，方可进入正式编码。**

## 目录清单

| 原型文件 | 覆盖范围 | 核心交互与验证点 | 对应工程实现 |
| --- | --- | --- | --- |
| [`web-core-workbench.html`](web-core-workbench.html) | Web 工作台首期 P0（M3） | 本机配对 / 远端 OIDC 登录、全局目标上下文与 `PROD` 强警示、服务/目标/物料、Schema 驱动表单与未知必填项只读降级、双目标发布计划与 Diff 对比、单目标回退与时间线、审批禁自批、脱敏审计、插件排空、浅色/深色主题与角色能力切换 | `apps/web/src/App.tsx`、`packages/ui/` |
| [`web-p1-modules.html`](web-p1-modules.html) | Web P1 扩展模块 | 按插件能力动态显隐菜单模拟、主机清单与受控批量作业（`RESULT_UNKNOWN` 零自动重放）、只读脱敏 SQL 工作台（`***MASKED***`）与审批工单、临时授权与应急破窗、网关金丝雀权重滑块与 NGINX 预览、内置轻量 CI / 冻结窗 / 漂移检测 / 权限过滤检索 | `apps/web/src/LazyP1Panels.tsx` |
| [`web-p1-depth.html`](web-p1-depth.html) | Web P1 深度治理（v0.2） | 资源依赖拓扑与变更影响面分析（`CAT-05`）、操作策略与多级会签审批链（`IAM-09`）、告警聚合去重与维护静默（`OBS-05`）、平台自监控与 HPA 控制权冲突守卫（`PLT-05` / `RUN-03`） | `apps/web/src/LazyGovernancePanels.tsx` |
| [`web-p2-delivery-redis.html`](web-p2-delivery-redis.html) | Web P2-A 效能与 Redis 治理（v0.2） | DORA 发布质量报表（去重分母 `REL-12`）、跨服务发布列车（`REL-11`）、多架构 ARM64/AMD64 发布前拦截（`CI-08`）、Redis 命令与键前缀受控工作台（`DB-12`） | `apps/web/src/LazyP2InsightsPanel.tsx` |
| [`web-p2-cloud-ops.html`](web-p2-cloud-ops.html) | Web P2-B 多云 FinOps、S3/MinIO 与平台运营（v0.3） | 默认只读多云成本分摊与未归属/闲置/公网暴露风险扫描（`CLD-01..07`，零自动删除）、SigV4 S3/MinIO 对象存储治理（`CLD-06`）、特性开关（`TPL-09`）、SHA-256 API Consumers 吊销（`GW-07`）、故障 Runbook（`PLT-09`）与策略影响预演（`IAM-13`） | `apps/web/src/LazyCloudOpsPanel.tsx` |
| [`web-p2-ops-governance.html`](web-p2-ops-governance.html) | Web P2-OpsGov 运维治理深化（v0.4） | 服务下线活跃流量阻断（`CAT-07`）、临时 PR 环境与回收留档（`CAT-08`）、错过高危定时任务待确认（`OPS-07`）、文件分发防穿越与 SHA-256 校验（`OPS-08`）、数据库诊断与二次确认终止会话（`DB-09`）、OpenAPI 破坏性变更检测与第三方 API 管理（`GW-06/08`）、Helm/K8s 节点维护 PDB 守卫（`RUN-09/12`） | `apps/web/src/LazyOpsGovPanel.tsx` |
| [`web-p3-edge-automation.html`](web-p3-edge-automation.html) | Web P3 边缘节点、受控自愈与容灾（v0.5） | 边缘离线节点过期命令跳过与繁忙窗口暂缓重启（`RUN-13`/`PLT-11`）、Runbook 自愈冷却期与超限熔断转人工（`PLT-10`）、IaC 计划摘要审批与销毁备份核验（`CLD-08`）、跨区容灾演练（`CLD-09`）、多网关迁移零静默丢弃鉴权检查（`GW-09`） | `apps/web/src/LazyP3EdgeAutoPanel.tsx` |
| [`web-p2p3-ecosystem.html`](web-p2p3-ecosystem.html) | Web 全生态 100% 闭环面板（v0.7） | 覆盖附录 A 全部剩余 15 项：SLO 错误预算限制发布（`OBS-09`）、事故复盘与脱敏调用链（`OBS-07/08`）、Kafka/RabbitMQ 死信受控重放（`DB-14`）、DB 恢复演练/多方言矩阵/多租户 RLS（`DB-10/11/13`）、Nacos/Apollo 漂移（`TPL-08`）、CRD/ArgoCD GitOps（`RUN-10/11`）、Caddy/Kong 限流与非幂等重试提示（`GW-04/05`）、补丁分批（`OPS-09`）、CI 配额隔离（`CI-09`）、凭据轮换与带痕审计导出（`IAM-08/12`） | `apps/web/src/LazyEcosystemPanel.tsx` |
| [`web-ux-onboarding.html`](web-ux-onboarding.html) | Web 体验优化、新手引导与命令面板（v0.8） | 五大分组能力门控侧边栏、`⌘K`/`Ctrl+K` 快速跳转命令面板、工作台四步新手引导与一键填充演示数据、选中 `prod` 目标时高对比生产警示横幅、可折叠授权能力抽屉、统一空状态引导卡、模式分签登录页与 `en-US` 零中文残留 | `apps/web/src/App.tsx`、`apps/web/src/components/` |
| [`web-edition-control.html`](web-edition-control.html) | Web 分级版本控制面与生产就绪度自检（v0.9） | 个人版 / 团队版 / 企业版实时切换、动态功能清单与单功能三态开关覆写（`inherit`/`enabled`/`disabled`）、清单 JSON 热导入导出与服务端 403 联动、Pre-GA 安全与就绪度评分卡 | `apps/web/src/LazyEditionPanel.tsx` |
| [`web-rbac-console.html`](web-rbac-console.html) | Web 可视化 RBAC 权限矩阵与受控审计控制台（v0.10） | 内置/自定义角色目录、主体角色绑定实时同步 Casbin、有效权限即时验算模拟器、受控运维控制台（高危命令阻断 + 不可篡改会话录屏） | `apps/web/src/LazyRbacConsolePanel.tsx` |
| [`web-enterprise-iam.html`](web-enterprise-iam.html) | Web 企业级 IAM、ABAC、作用域 PAT 与极简配置中心（v1.1） | 分组可视化复选框角色矩阵（替代手填动作串）、用户与嵌套组织架构、ABAC 属性规则构建器（`env=prod` 显式拒绝优先）、作用域 PAT（明文仅展示一次 + SHA-256）、LDAP/SAML/飞书/钉钉目录同步预演、分角色 SQL 脱敏策略、工作区级版本覆写与 10 行声明式配置自检 | `apps/web/src/LazyRbacConsolePanel.tsx`、`apps/web/src/LazyEditionPanel.tsx` |
| [`official-site-and-docs.html`](official-site-and-docs.html) | 企业级官方网站与 VitePress 在线文档门户 | 初版官网与在线文档门户原型 | `apps/docs/` |
| [`opsdock-minimalist-system.html`](opsdock-minimalist-system.html) | 极简克制单色工程设计系统（官网 + 文档 + 软件全端 UI） | 深度参考 `orca.dev`（极简黑 `#08090a`）与 `dimo-ai.com`（极简白 `#ffffff`）：彻底去除霓虹渐变与发光“AI 味”，采用居中 `500` 字重排版、1px 极细描边、黑白高对比主按钮、交互式完整 OpsDock 应用窗口演示与克制语义状态色 | `packages/ui/src/styles.css`、`apps/web/`、`apps/docs/` |
| [`web-cd-platform-ia.html`](web-cd-platform-ia.html) | 持续交付（CD）平台信息架构、术语体系与联动总览重构 | 彻底清除“物料”“运维治理深化”“全生态治理”等内部里程碑与 ERP 命名，重构为面向工程师的 4 层 CD 导航（`交付与发布 / 基础设施 / 稳定性治理 / 安全与系统`）、清爽面包屑顶栏、以及「应用与环境 → 制品与配置 → 变更审批 → 发布部署」四步联动交付总览 | `packages/client-core/src/i18n.ts`、`apps/web/src/App.tsx`、`apps/web/src/Lazy*.tsx` |
| [`web-v12-quota-gpu-executors.html`](web-v12-quota-gpu-executors.html) | Web v1.2.0 治理闭环、资源配额、GPU 算力运维与执行器去模拟化 | 延续 Orca/Dimo 极简单色深浅主题与 `zh-CN`/`en-US` 双语切换：能力门控 `quota` 挂入安全与系统（区分 `QUOTA_EXCEEDED` 与 `429 RATE_LIMITED`）、`gpu.inventory`/`gpu.quota`/`gpu.telemetry` 挂入基础设施（多源采集、TTL 抢占保护租约、XID 隔离与只读 FinOps 建议）、发布 6 重治理门禁链与执行器 live/sandbox 状态页 | `apps/web/src/LazyQuotaPanel.tsx`、`apps/web/src/LazyGpuComputePanel.tsx`、`apps/web/src/App.tsx` |
| [`desktop-shell.html`](desktop-shell.html) | Desktop Tauri 2 桌面壳（M4） | 本机 Sidecar 模式 vs 远端多实例连接切换、同名目标 `T-DEMO-A` 跨实例 Epoch 隔离提示、单实例锁状态、退出仅回收自有进程确认提示 | `apps/desktop/src-tauri/` |
| [`mobile-app.html`](mobile-app.html) | Mobile React Native 移动端（M5） | 手机视口交互原型：禁止手机回环地址校验、同 `releaseId`/`planDigest` 查看、审批操作、断网只读锁止（零离线自动提交）、后台恢复撤权即时锁屏、未知专用控件只读降级 | `apps/mobile/src/App.tsx` |
| [`rationality-review.md`](rationality-review.md) | 全端界面合理性评审报告 | 信息层级、防误操作摩擦设计、能力门控一致性、降级与离线安全、三端一致性逐项核验 | 全部前端与移动端 |

## 视觉与设计令牌规范

所有原型与正式 UI 共享 [`packages/ui/src/styles.css`](../../../packages/ui/src/styles.css) 的高密度工程风令牌：

- **色彩体系**：浅色（`#f5f6f8` 画布 / `#ffffff` 卡片 / `#2f54eb` 主色）与深色（`#0d1117` 画布 / `#161b22` 卡片 / `#58a6ff` 主色）；生产环境强制使用高对比警示色（`#fff1f0` / `#a8071a`，深色 `#3b1214` / `#ffa198`）。
- **排版与密度**：`13px` 工程正文、`12px` 表格与表单控件、`ui-monospace` 展示 ID / `planDigest` / SHA-256 / SQL / Diff，确保一屏承载关键发布决策信息而不拥挤。
- **能力驱动（Capability-Driven）**：导航与按钮不硬编码环境判断，完全由 `/api/v1/capabilities` 返回的 `features` 与 `actions` 驱动。

## 本地预览方式

所有 `.html` 原型均为**零外部运行时依赖的单文件高保真原型**，可直接在浏览器双击打开或在仓库根目录执行：

```bash
open docs/design/prototypes/web-core-workbench.html
open docs/design/prototypes/web-p1-modules.html
open docs/design/prototypes/desktop-shell.html
open docs/design/prototypes/mobile-app.html
```

## 原型静态预览图（Chrome 无头校验生成）

### Web 核心工作台（P0）
![Web Core Workbench Prototype](previews/web-core-workbench.png)

### Web P1 扩展业务模块与深度治理
![Web P1 Modules Prototype](previews/web-p1-modules.png)
![Web P1 Depth Governance Prototype](previews/web-p1-depth.png)

### Web P2–P3 效能洞察、多云治理、运维深化与全生态闭环
![Web P2 Delivery & Redis Prototype](previews/web-p2-delivery-redis.png)
![Web P2 Cloud Ops Prototype](previews/web-p2-cloud-ops.png)
![Web P2 Ops Governance Prototype](previews/web-p2-ops-governance.png)
![Web P3 Edge & Automation Prototype](previews/web-p3-edge-automation.png)
![Web P2-P3 Full Ecosystem Prototype](previews/web-p2p3-ecosystem.png)

### Web 体验引导、分级版本、RBAC 控制台与 v1.1 企业级 IAM
![Web UX & Onboarding Prototype](previews/web-ux-onboarding.png)
![Web Edition Control Prototype](previews/web-edition-control.png)
![Web RBAC & Console Prototype](previews/web-rbac-console.png)
![Web v1.1 Enterprise IAM & ABAC Prototype](previews/web-enterprise-iam.png)

### 企业级官网、极简克制设计系统与 CD 平台信息架构
![CD 平台信息架构与总览原型](previews/web-cd-platform-ia.png)
![极简设计系统浅色预览](previews/opsdock-minimalist-system.png)
![极简设计系统深色预览](previews/opsdock-minimalist-system-dark.png)
![Official Website & Docs Prototype](previews/official-site-and-docs.png)

### Desktop Tauri 2 桌面端
![Desktop Shell Prototype](previews/desktop-shell.png)

### Mobile React Native 移动端
![Mobile App Prototype](previews/mobile-app.png)
