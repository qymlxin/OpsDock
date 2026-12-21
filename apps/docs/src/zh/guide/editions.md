# 个人 / 团队 / 企业分级与动态功能开关

OpsDock 通过**同一个二进制**提供三大官方分级版本——**个人版（Personal）**、**团队版（Team）** 与 **企业版（Enterprise）**，并内置双库持久化、可运行期热更新的功能开关控制面（`internal/modules/edition`，Goose v7）。

## 三级能力矩阵对比

| 分级 | 官方预设配置 | 推荐存储与模式 | 默认开启能力 |
| --- | --- | --- | --- |
| **个人版 (`personal`)** | `configs/editions/personal.yaml` | SQLite WAL (`local`) | 11 项核心能力：服务与目标、不可变物料、模板、发布与回退、Sandbox / Docker / Systemd / PM2 部署器、主机作业、内置轻量 CI、分级开关面板 |
| **团队版 (`team`)** | `configs/editions/team.yaml` | PostgreSQL 16 (`server`) | 含个人版全部能力 + 10 项团队协作能力：多级审批与钉钉/飞书 OA、Kubernetes 部署、Prometheus/Grafana 观测、SQL 脱敏工作台与工单、临时授权与破窗、网关金丝雀、拓扑告警、DORA/发布列车/Redis、运维治理深化、**可视化 RBAC 与审计终端** |
| **企业版 (`enterprise`)** | `configs/editions/enterprise.yaml` | PostgreSQL 16 HA (`server`) | 含团队版全部能力 + 3 大企业治理套件：多云 FinOps 与 SigV4 S3、边缘离线自愈/IaC/容灾演练、附录 A 全生态（SLO 错误预算、事件复盘、MQ 死信重放、Nacos/ArgoCD GitOps、OS 补丁、CI 配额、凭据轮换与带痕审计导出） |

## 10 行声明式分级配置与启动（`v1.1.0`）

只需指定 `edition: personal | team | enterprise`，OpsDock 自动展开对应官方插件集（并在 `profile: server` 下自动剔除 `approval.sandbox`），无需手写 34 行插件清单；按需用 `plugins.extra` / `plugins.disable` 做增量微调：

```yaml
schemaVersion: 1
profile: server
edition: enterprise      # 自动展开企业版全量官方插件
storage:
  driver: postgres
  dsnRef: "env:OPSDOCK_PG_DSN"
identity:
  provider: oidc
plugins:
  disable: ["deploy.pm2"] # 可选精简剔除
```

```bash
# 查看任意预设的生效功能清单
./opsdock edition show --config configs/editions/personal.yaml

# 通过环境变量或命令行参数动态覆盖分级
OPSDOCK_EDITION=team ./opsdock start --config configs/editions/team.yaml
```

> **多租户工作区级覆写（`v1.1.0`）**：支持通过 `PUT /api/v1/edition/workspaces/{ws}` 按工作区独立覆盖版本与配额，并通过 `GET /api/v1/system/settings/check` 一键自检数据库、声明式插件展开与 Casbin 缓存命中状态。

## 运行期热切换、单功能三态开关与 JSON 清单热更新

拥有 `admin.edition.write` 权限的管理员无需重编即可动态调整：

1. **实时切换分级（`PUT /api/v1/edition/active`）**：切换至 `personal` 后，侧边栏自动隐藏企业/团队模块，服务端路由实时返回 `503 CAPABILITY_DISABLED`。
2. **单功能三态覆写（`PUT /api/v1/edition/features/{key}/override`）**：
   - `inherit`：跟随当前激活版本的最低分级规则；
   - `enabled`：强制开启（例如个人版用户按需单独打开 `db.workbench`）；
   - `disabled`：强制关闭（例如企业版按最小暴露面关闭未使用模块）。
3. **热更新功能清单 JSON（`PUT /api/v1/edition/manifest`）**：自由调整任意功能所属的 `minEdition`、默认开关与双语名称，自动落库 SQLite / PG16，重启持久生效。

::: tip 生产就绪度自检评分卡
在「分级版本与开关」页面底部实时展示 `/api/v1/system/readiness-report` 满分 100 的就绪评分卡，覆盖存储迁移、恢复模式、身份认证、接口限流/安全头及插件健康状态。
:::
