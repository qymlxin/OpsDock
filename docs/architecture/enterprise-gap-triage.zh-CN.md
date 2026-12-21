> **语言**: [English](enterprise-gap-triage.md) | **简体中文**

# OpsDock · 企业级差距评估与必要性分级规划（`v1.0.0` → `v1.1.0+`）

> 本文档客观梳理 OpsDock `v1.0.0` 在 100 项企业级运维、权限治理与配置场景中尚未覆盖的约 22 项差距，并按**工程必要性**严格划分为三类：**立即建设（`v1.1.0`）**、**后续版本规划（`v1.2+`）**、以及**明确不做（避免平台级臃肿，优先集成）**。

---

## 一、核心能力评分对比

| 评估维度 | `v1.0.0` 基线 | `v1.1.0` 目标 | 核心升级点 |
| --- | :---: | :---: | --- |
| **RBAC / ABAC / 企业级 IAM** | 78 / 100 | **95 / 100** | Epoch 缓存 Casbin 引擎 + 嵌套用户组 + 真 ABAC 属性策略 + 作用域 PAT + 目录同步 + 分角色 SQL 脱敏 |
| **配置简洁度与灵活性** | 75 / 100 | **94 / 100** | 10 行声明式 `edition:` 自动展开 + `plugins.extra`/`disable` 增量覆盖 + 工作区级版本覆写 + 系统自检面板 |
| **UI 原型先行与合理性合规** | 92 / 100 | **100 / 100** | 全部 15 个端/界面具备可交互原型与 Chrome 视觉校验；复选框权限矩阵彻底替代手填字符串 |

---

## 二、剩余 22 项企业级场景逐项分级与决策

### A 类 — 立即实现（`v1.1.0`：高 ROI、控制面核心竞争力）

这 9 项直接决定大中型企业是否能将 OpsDock 作为生产主控台（高并发性能、真实组织架构映射、最小权限自动化、极简配置体验），且不引入平台臃肿：

| # | 场景 / 缺口 | 真实痛点 | `v1.1.0` 工程落地方案 |
| :---: | --- | --- | --- |
| **1** | **Casbin 每次请求全量查库重建引擎** | 旧版 `authz.Engine.Authorize()` 每次鉴权都全量拉取 `policy_rules` 并重建 `casbin.Enforcer`，高并发或万级策略下延迟飙升。 | **按工作区 Epoch 缓存的 Enforcer**（`sync.RWMutex` + 单调版本号 + 5s 跨副本兜底 TTL），策略/绑定/ABAC/用户组变更时瞬时失效重建。 |
| **2** | **缺少用户与嵌套组织架构目录** | 直接对裸字符串绑定权限，团队调岗或按部门授权时难以维护（如 `alice` → `payment-team` → `eng-dept`）。 | 双库 Goose v9 新增 `iam_users`、`iam_groups`、`iam_group_members`，鉴权时自动防环递归展开全部上级用户组。 |
| **3** | **缺少真 ABAC（属性访问控制）** | 企业更希望按标签/属性写一条规则（“允许 `payment-team` 在 `env=staging` 发布，禁止 `env=prod` 或 `tier=P0` 发布”），而非逐个列举 targetId。 | 新增 `iam_abac_rules`，在 `Authorize()` 中动态匹配目标属性（`environment`、`isProduction`、`tier`、`owner`），**显式 `deny` 永远优先**。 |
| **4** | **缺少作用域服务账号与个人访问令牌（PAT）** | CI/CD 流水线与巡检脚本需要 `opd_pat_...` 最小权限令牌（限定动作 + 限定目标 + TTL + 一键吊销），绝不能复用管理员会话。 | 新增 `iam_tokens`（仅存 SHA-256 摘要，明文仅创建时展示一次），接入 `identity.Service.Authenticate()` 并在 `Authorize()` 中强制取令牌作用域交集。 |
| **5** | **缺少企业目录同步（LDAP / AD / SAML / 飞书 / 钉钉）** | 企业已在外部目录维护组织与分组，需要按组自动映射角色，避免双边手工维护。 | 提供 `POST /api/v1/iam/directory-sync/{preview,apply}`，支持预演差异与幂等同步 LDAP/SAML 2.0/飞书/钉钉群组到角色绑定。 |
| **6** | **SQL 敏感列脱敏未分角色配置** | 合规审计或 DBA 破窗场景需要按角色控制某些列是否脱敏，而非所有角色一刀切。 | 新增 `iam_field_mask_policies`，支持按 `(role, tablePattern, columnPattern) → mask | unmask` 细粒度策略并全程留痕审计。 |
| **7** | **版本分级仅支持实例全局切换** | 多租户企业希望核心生产工作区启用 `enterprise`，内部测试工作区限定 `team`。 | 新增 `workspace_edition_overrides` 与 `GET/PUT /api/v1/edition/workspaces/{ws}`，支持按工作区覆盖版本与配额。 |
| **8** | **YAML 配置需手写 34 个插件 ID** | `configs/editions/enterprise.yaml` 原需列出 34 行 `plugins.enabled`，运维心理负担重。 | 支持声明式 **`edition: personal \| team \| enterprise`** 自动展开默认插件集，并支持 **`plugins.extra`** / **`plugins.disable`** 增量增删，配置缩短至 **~10 行**！ |
| **9** | **角色编辑靠手填动作字符串、系统自检分散** | 手填逗号分隔动作易拼错；运维缺少统一的配置连通性与缓存命中自检视图。 | **分组复选框权限矩阵** + 六标签页企业 IAM 控制台 + **统一系统设置与连通性自检面板**。 |

---

### B 类 — 后续迭代规划（`v1.2.0` – `v1.3.0`：高价值独立里程碑）

这 4 项属于 OpsDock 合理演进方向，但架构复杂度独立，安排在后续 Minor 版本专项推进：

| # | 场景 | 目标版本 | 暂缓原因 |
| :---: | --- | :---: | --- |
| **10** | **真实交互式 WebSocket PTY 终端（SSH / K8s Exec + 录屏回放）** | `v1.2.0` | 当前受控审计控制台已覆盖高危命令拦截与不可篡改审计；真 PTY 需独立处理双向流控、窗口缩放与 asciinema 二进制存储。 |
| **11** | **进程外 gRPC 插件协议** | `v1.2.0` | 当前内置契约插件已稳定承载 34 个模块；跨语言（Rust/Python/闭源）插件隔离待插件生态需求明确后引入。 |
| **12** | **带护栏的 AI Ops Copilot** | `v1.3.0` | 仅做只读根因归因与发布草案生成（严禁无审批直写生产），需配套 PII 脱敏与多模型适配层。 |
| **13** | **跨地域多控制面联邦调度** | `v1.3.0` | 单控制面 + PG16 多副本已可稳定支撑数千目标；跨洲多活控制面仅超大规模组织需要。 |

---

### C 类 — 明确不做（避免平台级臃肿：集成而非重造轮子）

以下 9 类属于独立大型基础设施平台，强行内建会导致 OpsDock 失去轻量、可控、零黑盒的核心优势，**统一通过标准化接口集成**：

| # | 明确不内建的平台范围 | 不做的原因 | OpsDock 标准集成方式 |
| :---: | --- | --- | --- |
| **14** | **独立企业级 IdP / HRIS 人事系统** | 重造 Okta / Keycloak / AD 会大幅扩大认证攻击面。 | 集成 OIDC/JWT + `v1.1.0` 目录同步（LDAP/SAML/飞书/钉钉）。 |
| **15** | **商业 SaaS 计费、账单与支付网关** | OpsDock 定位自托管运维控制面，非 ERP/计费平台。 | 使用分级版本清单与工作区覆写（`v1.1.0`）。 |
| **16** | **分布式日志 / 链路 / 指标时序存储引擎** | 重造 Prometheus / Loki / ClickHouse / Tempo 得不偿失。 | 通过 `observe.links`、Alertmanager 与 SLO 门禁集成。 |
| **17** | **完整 Git 代码托管与重型 CI 构建集群** | 重造 GitLab / GitHub Actions 属于重复建设。 | 保持 `ci.builtin` 轻量，外部 CI 产出的 OCI 摘要直接入库。 |
| **18** | **物理机 IPMI/PXE 装机与重型硬件 CMDB** | 机房物理资产生命周期交给 NetBox / MAAS。 | 通过 `catalog` 与 `ops` 同步主机资产元数据。 |
| **19** | **企业级 ITSM / 工单客服系统** | 与 Jira Service Management / ServiceNow 重复。 | 通过 `approvals` 与钉钉/飞书/Webhook 绑定审批摘要。 |
| **20** | **私有镜像仓库与二进制制品库** | Harbor / GHCR / ECR 已成熟解决分层存储与漏洞扫描。 | `artifact.oci` 固定不可变 `sha256:` 摘要。 |
| **21** | **数据面 WAF / DDoS / 四层负载均衡** | 流量清洗与包转发属于 Cloudflare / Envoy / NGINX / F5。 | `gateway` 负责声明式路由与金丝雀权重编排。 |
| **22** | **企业级 SIEM / SOAR 安全态势平台** | 长期安全关联分析交给 Splunk / Sentinel / Wazuh。 | 通过带痕 SHA-256 审计导出（`ecosystem`）对接外部 SIEM。 |

---

## 三、全量 UI 原型审计与合理性修复记录

本次对 Web / Desktop / Mobile / 官网与文档的全部界面逐一核查 `docs/design/prototypes/`：

1. **覆盖度核验**：`v0.1` 至 `v1.0.0` 的全部 14 个界面均已有对应的 HTML 原型与 Chrome 预览图（零遗漏）。
2. **本次发现并同步修复的 3 项合理性问题**：
   - **归档预览图补全**：`docs/design/prototypes/README.md` 与 `README.zh-CN.md` 此前仅嵌入了 4 张预览图，现补全全部预览图画廊。
   - **中英文评审表对齐**：`docs/design/prototypes/rationality-review.zh-CN.md` 补全 `v0.2`–`v1.1.0` 全部界面评审表，与英文版 1:1 一致。
   - **企业 IAM 与配置交互升级（新增原型 `web-enterprise-iam.html`）**：
     - 将手填动作字符串升级为**按模块分组的复选框权限矩阵**（支持组内全选与一键保存自定义角色）；
     - 新增 **用户与嵌套组、ABAC 属性规则构建器、作用域 PAT 令牌（明文仅显示一次 + 吊销）、目录同步预演与分角色 SQL 脱敏**；
     - 在版本与设置页新增 **工作区级版本覆写** 与 **统一系统配置与连通性自检（含 Casbin 缓存命中与声明式配置展开状态）**。
