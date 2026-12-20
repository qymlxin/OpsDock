# Multi-Replica Server Deployment (PG16 / Docker / Helm)

OpsDock scales horizontally on **PostgreSQL 16** using the exact same `opsdock` binary by assigning independent process roles via `--roles`.

## 1. Multi-Replica Process Topology

| Role | Scaling Characteristics | Responsibilities |
| --- | --- | --- |
| `api` | Stateless N-replica | Chi v5 HTTP API, Casbin RBAC, Edition gate, SSE cursor-resumed event streams |
| `scheduler` | Active/Active with DB unique triggers | Evaluates scheduled plans/cron windows with zero duplicate release creation |
| `worker` | Horizontally scalable N-replica | Claims jobs with DB clock leases + monotonic `claim_generation` fencing tokens; verifies plugin compatibility before claiming |

```bash
# 1. Supply PostgreSQL 16 DSN via env: or file: reference (plaintext DSN is rejected in server mode)
export OPSDOCK_DATABASE_URL="postgres://opsdock:secret@pg-ha.internal:5432/opsdock?sslmode=require"

# 2. Run Goose v1-v8 migrations once (protected by PostgreSQL advisory lock)
./opsdock migrate --config configs/server.yaml

# 3. Scale each role independently
./opsdock start --config configs/server.yaml --roles api
./opsdock start --config configs/server.yaml --roles scheduler
./opsdock start --config configs/server.yaml --roles worker
```

## 2. Production Docker Compose (GHCR Multi-Arch)

Official multi-architecture images (`linux/amd64` + `linux/arm64`) are published automatically on every SemVer tag to `ghcr.io/qymlxin/opsdock`:

```bash
docker pull ghcr.io/qymlxin/opsdock:v1.0.0
docker compose -f deploy/docker-compose.prod.yml up -d
```

## 3. Kubernetes Helm Chart

```bash
helm upgrade --install opsdock ./deploy/helm/opsdock \
  --namespace opsdock --create-namespace \
  --set image.repository=ghcr.io/qymlxin/opsdock \
  --set image.tag=v1.0.0 \
  --set edition=enterprise \
  --set replicaCount.api=2 \
  --set replicaCount.worker=2
```

### Health Probes

- **Liveness**: `GET /health/live` → `{"status":"ok","version":"1.0.0"}`
- **Readiness**: `GET /health/ready` → verifies DB connectivity & surfaces `recoveryMode` (`false` when ready for normal dispatch)
- **Production Scorecard**: `GET /api/v1/system/readiness-report` (authenticated) → scores DB, recovery mode, identity, rate limiting, and plugins out of 100.
