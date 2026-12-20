# 生产安全上线自检清单

在将 `server` 模式上线至生产网络前，请逐项核验以下基线并确保 `GET /api/v1/system/readiness-report` 返回 `ready`：

| 编号 | 安全控制项 | 核验要求 |
| --- | --- | --- |
| 1 | **身份认证与 OIDC** | 生产多副本配置 `identity.provider: oidc` + HTTPS Discovery/JWKS RS256；`server` 模式启动时硬拦截 `test-identity` 与明文密钥（`ARC-21`）。 |
| 2 | **零明文凭据** | 所有数据库 DSN 与第三方连接器凭据均通过 `env:` 或 `file:` 引用注入（如 K8s Secret），日志与审计自动脱敏。 |
| 3 | **最小权限 RBAC 与禁自批** | 通过「RBAC 与审计终端」按目标范围分配最小角色；生产审批强制独立审批人，服务端阻断申请人自批。 |
| 4 | **分级最小暴露面** | 按需选用 `personal` / `team` 分级或在开关面板关闭未使用模块，禁用路由返回 `503 CAPABILITY_DISABLED`，未启用插件保持 `FactoryCalls == 0`。 |
| 5 | **限流与安全响应头** | 在 TLS 网关后配置 `http.rateLimitPerMin`，所有响应均带 `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy` 与 `X-RateLimit-*`（超限返回 `429 RATE_LIMITED`）。 |
| 6 | **脱敏 SQL 与审计终端** | 日常排查统一使用只读脱敏 SQL（`***MASKED***`）、双人审批 DML 工单与内置高危命令拦截的受控审计终端。 |
| 7 | **备份与恢复演练** | 上线前在演练环境实测 `opsdock backup` / `opsdock restore` 并确认 `recovery_mode = true` 防重放闸门生效。 |
