# 五分钟快速上手

无需安装外部数据库，三分钟即可在本机跑通完整 OpsDock 控制面；或直接连接 PostgreSQL 16 部署多副本生产集群。

## 方式一：原生桌面安装包（推荐个人与团队日常使用）

前往 [GitHub Releases `v1.0.0`](https://github.com/qymlxin/OpsDock/releases/tag/v1.0.0) 下载对应平台的 Tauri 2 安装包：

- **macOS (Apple Silicon)**：`opsdock-desktop-v1.0.0-darwin-arm64.tar.gz`
- **Linux (`amd64`)**：`opsdock-desktop-v1.0.0-linux-amd64.deb`
- **Windows (`amd64`)**：`opsdock-desktop-v1.0.0-windows-amd64-setup.exe`

桌面端在本地模式下会自动托管私有 Go Sidecar 并在退出时安全清理；切换至远端模式时零本机进程，直连团队 HTTPS 服务。

## 方式二：单文件二进制 + 内嵌 Web 工作台

```bash
# 1. 编译或下载 v1.0.0 二进制与 Web 静态包
go build -mod=readonly -o bin/opsdock ./cmd/opsdock
pnpm --filter @opsdock/web build

# 2. 查看所选分级版本包含的功能清单（personal | team | enterprise）
./bin/opsdock edition show --config configs/editions/enterprise.yaml

# 3. 启动控制面并挂载 Web 工作台
./bin/opsdock start \
  --config configs/editions/enterprise.yaml \
  --static-dir ./apps/web/dist \
  --listen 127.0.0.1:8080
```

### 首次本机配对登录

首次启动会在 `<dataDir>/pairing.token` 自动生成一次性配对码：

```bash
cat .opsdock-data/enterprise/pairing.token
```

1. 浏览器访问 `http://127.0.0.1:8080`。
2. 在「本机配对（Local）」页签粘贴配对码并点击**登录工作台**。
3. 在工作台**新手引导**卡片点击 **一键填充演示数据**，自动创建 `order-api`、`payment-worker`、`T-DEMO-A (staging)`、`T-PROD-A (prod)`、不可变 OCI/YAML 物料、主机、特性开关与临时 PR 环境。
4. 随时按下 `⌘K`（macOS）或 `Ctrl+K`（Windows/Linux）快速跳转任意模块或动作。

## 方式三：Docker Compose / GHCR 多架构镜像

```bash
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d
```

::: warning 生产环境部署提醒
多副本生产环境请使用 PostgreSQL 16 + OIDC HTTPS 认证，并按 [多副本部署指南](/zh/operations/deployment) 与 [生产安全上线自检清单](/zh/operations/security) 逐项核验。
:::
