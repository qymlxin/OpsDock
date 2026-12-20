# 多副本生产部署（PostgreSQL 16 / Docker / Helm）

OpsDock 通过同一份 `opsdock` 二进制按 `--roles` 角色拆分实现 **PostgreSQL 16 多副本水平扩展**。

## 一、多副本角色拓扑

| 进程角色 | 扩容方式 | 职责说明 |
| --- | --- | --- |
| `api` | 无状态 N 副本 | Chi v5 HTTP API、Casbin RBAC、分级版本门控与 SSE 游标续传事件流 |
| `scheduler` | 双活 + 数据库唯一约束 | 评估定时发布与冻结窗，数据库唯一键确保仅触发 1 单 |
| `worker` | N 副本水平扩容 | 基于数据库时钟租约 + 单调 `claim_generation` fencing token 认领任务，执行前校验本节点插件兼容性 |

```bash
# 1. 通过 env: 或 file: 注入 PostgreSQL 16 DSN（server 模式硬拦截明文 DSN）
export OPSDOCK_DATABASE_URL="postgres://opsdock:secret@pg-ha.internal:5432/opsdock?sslmode=require"

# 2. 执行一次 Goose v1-v8 迁移（内置 PostgreSQL Advisory Lock）
./opsdock migrate --config configs/server.yaml

# 3. 按角色独立启动与扩容
./opsdock start --config configs/server.yaml --roles api
./opsdock start --config configs/server.yaml --roles scheduler
./opsdock start --config configs/server.yaml --roles worker
```

## 二、生产 Docker Compose（GHCR 多架构镜像）

每个正式版本自动推送 `linux/amd64` + `linux/arm64` 多架构镜像至 `ghcr.io/qymlxin/opsdock`：

```bash
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d
```

## 三、Kubernetes Helm Chart

```bash
helm upgrade --install opsdock ./deploy/helm/opsdock \
  --namespace opsdock --create-namespace \
  --set image.repository=ghcr.io/qymlxin/opsdock \
  --set image.tag=v1.0.0 \
  --set edition=enterprise \
  --set replicaCount.api=2 \
  --set replicaCount.worker=2
```

### 健康与就绪探针

- **存活探针**：`GET /health/live` → `{"status":"ok","version":"1.0.0"}`
- **就绪探针**：`GET /health/ready` → 检查数据库连通性并暴露 `recoveryMode`
- **生产自检评分卡**：`GET /api/v1/system/readiness-report`（需认证）→ 实时评估存储、恢复模式、认证、限流与插件健康度。
