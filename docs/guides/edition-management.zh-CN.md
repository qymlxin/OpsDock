> **语言**: [English](edition-management.md) | **简体中文**

# OpsDock · 个人 / 团队 / 企业分级版本与功能开关指南

OpsDock 通过**同一个二进制**支持三大分级版本（`personal` 个人版 / `team` 团队版 / `enterprise` 企业版），并内置可运行期热更新的功能清单与单功能三态开关，全程受 RBAC 与服务端 403/503 权威门控保护。

## 一、三级版本能力矩阵

| 分级 | 官方预设配置 | 适用场景 | 默认开启能力 |
| --- | --- | --- | --- |
| **个人版 (`personal`)** | [`configs/editions/personal.yaml`](../../configs/editions/personal.yaml) | 个人开发者 / 单机零依赖运维 | 本地 SQLite、服务与目标、不可变物料、模板、发布与回退、沙箱/Docker/Systemd/PM2 部署器、主机作业、内置轻量 CI、分级开关面板 |
| **团队版 (`team`)** | [`configs/editions/team.yaml`](../../configs/editions/team.yaml) | 研发/SRE 团队协作与 PG16 多副本 | 含个人版全部能力 + 多级审批与钉钉/飞书 OA、Kubernetes 部署、Prometheus 观测、SQL 只读脱敏工作台与工单、临时授权与破窗、网关金丝雀、拓扑告警、DORA/发布列车/Redis、运维治理深化、**可视化 RBAC 与受控审计终端** |
| **企业版 (`enterprise`)** | [`configs/editions/enterprise.yaml`](../../configs/editions/enterprise.yaml) | 多云 / 合规 / 边缘规模化治理 | 含团队版全部能力 + 多云 FinOps 与 SigV4 S3、特性开关与 API Consumers、策略预演、边缘离线发布、自愈熔断、IaC/容灾演练、附录 A 全生态（SLO 预算、事件复盘、MQ 重放、Nacos/GitOps、OS 补丁、CI 配额、轮换与带痕审计导出） |

## 二、快速启动不同分级

```bash
./bin/opsdock edition show --config configs/editions/personal.yaml
./bin/opsdock start --config configs/editions/personal.yaml
# 支持命令行参数或环境变量覆盖：
OPSDOCK_EDITION=team ./bin/opsdock start --config configs/editions/team.yaml
```

## 三、运行期热切换、单功能开关与清单热更新

拥有 `admin.edition.write` 权限的管理员可在 Web 工作台「分级版本与开关」或通过 API 实时调整：
1. **实时切换分级**：`PUT /api/v1/edition/active`，侧边栏与服务端路由门控立即生效。
2. **单功能三态开关**：`PUT /api/v1/edition/features/{key}/override` 支持 `inherit`（跟随版本）、`enabled`（例如在个人版单独开启 SQL 工作台）与 `disabled`（例如在企业版按需关闭某个模块）。
3. **热更新功能清单 JSON**：`PUT /api/v1/edition/manifest` 可动态调整哪些功能属于个人/团队/企业版，双库持久化，重启不丢失。
