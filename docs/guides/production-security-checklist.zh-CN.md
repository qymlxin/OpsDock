> **语言**: [English](production-security-checklist.md) | **简体中文**

# OpsDock · 生产安全上线自检清单

在将 `server` 模式上线生产前，请逐项核对以下清单并查看 `GET /api/v1/system/readiness-report` 评分卡：

1. **身份认证**：生产多副本使用 `identity.provider: oidc` + HTTPS（`server` 模式硬拦截 `test-identity` 与明文凭据）。
2. **零明文密钥**：数据库 DSN 与第三方连接器密钥一律通过 `env:` 或 `file:` 注入（如 K8s Secret）。
3. **最小权限 RBAC 与审批分离**：通过「RBAC 与审计终端」按目标范围分配 `release_manager` / `approver` / `operator` / `auditor` / `viewer`，生产目标强制独立审批（服务端禁自批）。
4. **分级最小暴露面**：按需选择 `personal` / `team` / `enterprise` 分级并通过开关关闭不需要的模块，禁用模块返回 `503 CAPABILITY_DISABLED` 且未启用插件 `FactoryCalls == 0`。
5. **接口限流与安全响应头**：在 TLS 网关后合理配置 `http.rateLimitPerMin`，核验 `X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`。
6. **脱敏 SQL 与审计终端**：日常排查统一走只读脱敏 SQL 工作台与受控审计终端（内置高危命令阻断与全量录屏）。
7. **备份与恢复演练**：上线前在演练环境跑通 `opsdock backup` + `opsdock restore` 及 `recovery_mode` 对账流程。
