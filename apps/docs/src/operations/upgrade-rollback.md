# In-Place Upgrade, Backup & Rollback Manual

## SemVer 2.0.0 Upgrade Guarantees (`v1.x`)

- **PATCH (`v1.0.Z`)**: Zero DB schema migrations, zero new required config keys—safe drop-in binary or container image replacement.
- **MINOR (`v1.Y.0`)**: Additive forward-only Goose migrations (`CREATE TABLE` or nullable/defaulted columns). Older `v1.x` Web/Desktop/Mobile clients continue working cleanly.
- **MAJOR (`v2.0.0`)**: Review migration notes before upgrading.

## 1. Pre-Upgrade Online Backup

Always capture a verified backup before upgrading:

```bash
# Local SQLite (Personal)
./opsdock backup --config configs/editions/personal.yaml --out /backups/opsdock-pre-upgrade.sqlite

# Multi-Replica PostgreSQL 16 (Team / Enterprise)
./opsdock backup --config configs/server.yaml --out /backups/opsdock-pre-upgrade.sql
```

## 2. Rolling Multi-Replica Upgrade Order

1. Run `./opsdock migrate --config configs/server.yaml` once (safe under PostgreSQL advisory lock).
2. Roll `worker` replicas first, then `scheduler`, then `api`.
3. Verify `/health/ready` reports `{"status":"ready","recoveryMode":false}` and `/api/v1/system/readiness-report` returns `status: "ready"`.

## 3. Backup Restoration & `recovery_mode` Safety Gate (`ARC-19`)

```bash
./opsdock restore --config configs/server.yaml --in /backups/opsdock-pre-upgrade.sql
```

::: warning Automatic `recovery_mode = true`
Restoring a backup automatically flips `recovery_mode = true` in persistent storage. While active, OpsDock **blocks automatic job dispatch** so any in-flight external deployment from before the crash cannot be duplicated. Reconcile in-flight operations (`reconcile`), confirm live target state, and clear recovery mode to resume normal scheduling.
:::
