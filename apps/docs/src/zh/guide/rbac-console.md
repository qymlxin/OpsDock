# 可视化 RBAC 权限矩阵与受控审计终端

自 `v0.10.0` 起引入（**团队版**与**企业版**默认开启，**个人版**可在开关面板按需开启），`rbacconsole` 插件将 Casbin 实时权限治理与受控审计终端整合于同一面板。

## 一、可视化 RBAC 角色矩阵（实时同步 Casbin）

每个工作区自动初始化 6 套最小权限内置角色，并支持新增自定义角色（`POST /api/v1/rbac/roles`）：

| 内置角色 | 适用岗位 | 核心权限范围 |
| --- | --- | --- |
| `owner` | 工作区管理员 | `*`（工作区全部管理与执行权限） |
| `release_manager` | 发布经理 | `catalog.*`、`target.*`、`material.*`、`template.*`、`release.*` |
| `approver` | 独立审批人 | `approval.read`、`approval.decide`、`release.read` |
| `operator` | 值班 SRE / 运维 | `ops.*`、`db.query`、`console.exec`、`release.rollback`、`governance.topology` |
| `auditor` | 安全审计员 | `audit.read`、`release.read`、`approval.read`、`ecosystem.read`、`rbac.read` |
| `viewer` | 只读观察员 | `catalog.read`、`target.read`、`material.read`、`release.read` |

### 实时策略联动与有效权限模拟器

- 创建绑定（`POST /api/v1/rbac/bindings`）后，系统立即按主体、项目与目标范围将角色动作同步写入 Casbin `policy_rules` 表，多副本即时生效。
- 点击「撤回」（`DELETE /api/v1/rbac/bindings/{id}`）立即清除对应 Casbin 策略。
- 通过**实时有效权限模拟器**（`POST /api/v1/rbac/check`），输入任意主体、目标与动作即可即时验算 `ALLOW` / `DENY` 及命中原因。

## 二、受控审计运维控制台

每次会话（`POST /api/v1/console/sessions`）必须显式绑定 `targetId` 并通过 `console.exec` 授权，全部输入与输出均持久化写入不可篡改的 `console_transcripts` 表：

::: danger 内置高危命令阻断护栏
执行任何命令（`POST /api/v1/console/sessions/{id}/exec`）前，服务端强制经过高危命令规则引擎，实时拦截 `rm -rf /`、`mkfs`、`dd if=`、`shutdown`、`reboot`、`chmod -R 777 /`、`:(){`、`DROP DATABASE`、`DROP TABLE`、`TRUNCATE TABLE`、`curl | sh` 等破坏性指令，返回 `BLOCKED_DANGEROUS_COMMAND` 并同步写入会话录屏与工作区审计日志。
:::
