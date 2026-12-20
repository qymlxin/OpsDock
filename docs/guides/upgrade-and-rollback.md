> **Language**: **English** | [简体中文](upgrade-and-rollback.zh-CN.md)

# OpsDock · In-Place Upgrade, Backup & Rollback Manual

## 1. Compatibility Contract (`v1.x`)
- **PATCH (`v1.0.Z`)**: Zero DB schema migrations, zero new required config keys—safe drop-in binary/image replacement.
- **MINOR (`v1.Y.0`)**: Additive forward-only Goose migrations (`CREATE TABLE` / nullable or defaulted columns); older `v1.x` Web/Desktop/Mobile clients continue operating smoothly.
- **MAJOR (`v2.0.0`)**: Read release notes before upgrading.

## 2. Pre-Upgrade Backup (Mandatory for Production)
```bash
# SQLite (local / personal)
./bin/opsdock backup --config configs/editions/personal.yaml --out /backups/opsdock-pre-upgrade.sqlite

# PostgreSQL 16 (server / team / enterprise)
./bin/opsdock backup --config configs/server.yaml --out /backups/opsdock-pre-upgrade.sql
```

## 3. Rolling Upgrade Steps (PostgreSQL 16 Multi-Replica)
1. Run `opsdock migrate --config configs/server.yaml` (uses PostgreSQL advisory lock—safe to run once before rolling pods).
2. Roll `worker` replicas first, then `scheduler`, then `api`.
3. Verify `/health/ready` returns `{"status":"ready","recoveryMode":false}` and `/api/v1/system/readiness-report` reports `status: "ready"`.

## 4. Disaster Recovery & `recovery_mode`
Restoring a backup via `opsdock restore` automatically sets `recovery_mode = true` to block duplicate automatic job dispatch until operators reconcile in-flight external operations (`ARC-19`).
