# Quick Start

Launch OpsDock locally in minutes with zero external database dependencies—or connect to PostgreSQL 16 for multi-replica production clusters.

## Option 1: Native Desktop App (Recommended for Personal & Team)

Download the pre-built Tauri 2 installer from [GitHub Releases `v1.0.0`](https://github.com/qymlxin/OpsDock/releases/tag/v1.0.0):

- **macOS (Apple Silicon)**: `opsdock-desktop-v1.0.0-darwin-arm64.tar.gz`
- **Linux (`amd64`)**: `opsdock-desktop-v1.0.0-linux-amd64.deb`
- **Windows (`amd64`)**: `opsdock-desktop-v1.0.0-windows-amd64-setup.exe`

The desktop shell manages its own private local Go sidecar in Local mode (0 stray processes on exit) or connects directly to a remote team HTTPS server with zero local sidecar spawned.

## Option 2: Single Binary + Embedded Web UI

```bash
# 1. Build or download the v1.0.0 binary & Web UI
go build -mod=readonly -o bin/opsdock ./cmd/opsdock
pnpm --filter @opsdock/web build

# 2. Validate your chosen edition preset (personal | team | enterprise)
./bin/opsdock edition show --config configs/editions/enterprise.yaml

# 3. Start OpsDock with the Web Workbench served on http://127.0.0.1:8080
./bin/opsdock start \
  --config configs/editions/enterprise.yaml \
  --static-dir ./apps/web/dist \
  --listen 127.0.0.1:8080
```

### First-Time Sign-In (Local Pairing)

On initial boot, OpsDock writes a one-time pairing token to `<dataDir>/pairing.token`:

```bash
cat .opsdock-data/enterprise/pairing.token
```

1. Open `http://127.0.0.1:8080` in your browser.
2. Paste the pairing token under **Local Pairing** and click **Sign In to Workbench**.
3. On the Workbench **Quick-Start Guide**, click **Load Interactive Demo Data** to seed sample services (`order-api`, `payment-worker`), `T-DEMO-A` (staging) & `T-PROD-A` (prod) targets, immutable OCI/YAML materials, hosts, feature flags, and ephemeral environments in one click!
4. Press `⌘K` (macOS) or `Ctrl+K` (Windows/Linux) to jump instantly to any module or action.

## Option 3: Docker Compose / GHCR Multi-Arch Image

```bash
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d
```

::: warning Production Deployments
For multi-replica production servers, configure PostgreSQL 16 + OIDC HTTPS authentication and follow the [Server Deployment Guide](/operations/deployment) and [Production Security Checklist](/operations/security).
:::
