# P1, P2, P3 & Full Appendix A Ecosystem Modules

OpsDock delivers **100% coverage of all P0, P1, P2, and P3 product modules**, each cleanly packaged as a capability-gated plugin with an independent lazy-loaded Web chunk.

## P1 Operations, Database & Governance

- **Hosts & Controlled Batch Jobs (`OPS-01..06`)**: Host inventory, versioned job templates, SSH/shell execution, and `RESULT_UNKNOWN` zero-replay protection.
- **Host Deployers (`RUN-04..06`)**: `deploy.docker`, `deploy.systemd`, and `deploy.pm2` alongside `deploy.kubernetes` (`RUN-01..02`).
- **Database Governance (`DB-01..08`)**: Table allowlists, Read-Only Masked SQL Workbench (`***MASKED***`), and dual-approval DML tickets across SQLite, PostgreSQL, and MySQL.
- **Temporary Access & Break-Glass (`IAM-07/10`)**: TTL-bound temporary grants with automatic reclaimer and emergency break-glass flagged `reviewNeeded=true`.
- **Gateway Canary & Built-in CI (`GW-01..03`, `CI-04..07`)**: Weighted canary routes, live NGINX config preview, freeze windows, drift detection, and authz-filtered global search.
- **P1-Depth Governance**: Blast-radius dependency topology (`CAT-05`), multi-stage countersign policies (`IAM-09`), Alertmanager dedup & maintenance silences (`OBS-05`), platform self-monitoring (`PLT-05`), and HPA manual-scale conflict guard (`RUN-03`).

## P2 Delivery Insights, Multi-Cloud FinOps & OpsGov

- **Delivery Insights & Redis (`REL-11/12`, `CI-08`, `DB-12`)**: Retry-dedup DORA metrics, frozen cross-service release trains, multi-arch ARM64/AMD64 preflight guard, and pure-Go RESP2 Redis key-prefix/command governance.
- **Multi-Cloud FinOps & S3/MinIO (`CLD-01..07`, `TPL-09`, `GW-07`, `PLT-09`, `IAM-13`)**: Read-only cost allocation, unallocated/idle(`>=14d`)/public-exposure recommendations (zero auto-delete), pure-Go SigV4 S3/MinIO plugin, feature flags, SHA-256 API consumer revocation, runbooks, and non-mutating IAM policy dry-run.
- **Extended OpsGov (`CAT-07/08`, `OPS-07/08`, `DB-09`, `GW-06/08`, `RUN-09/12`)**: Active-traffic service decommission guard, ephemeral PR environments, missed dangerous cron confirmation, SHA-256 file distribution with path-traversal guard, live DB session diagnostics & 2-step kill, OpenAPI breaking-change guard, Helm diff, and K8s node drain PDB guard.

## P3 Edge, Self-Healing & Full Ecosystem Closure

- **Edge & Resilience (`RUN-13`, `PLT-10/11`, `CLD-08/09`, `GW-09`)**: Offline edge rollout skipping expired commands & deferring busy-window reboots, Runbook self-healing circuit breaker to human escalation, IaC plan digest & destroy backup gate, cross-region DR drills, and multi-gateway zero-silent-auth-drop migration checks.
- **Full Ecosystem (`OBS-07..09`, `DB-10/11/13/14`, `TPL-08`, `RUN-10/11`, `GW-04/05`, `OPS-09`, `CI-09`, `IAM-08/12`)**: SLO error-budget release restrictions, incident postmortems & masked traces, Kafka/RabbitMQ controlled DLQ replay, DB restore drills / multi-dialect capability matrix / multi-tenant RLS, Nacos/Apollo external config drift, K8s CRD & ArgoCD GitOps sync, Caddy/Kong policies, OS patch batches, CI runner quota pools, credential rotation, and self-audited SHA-256 audit log export.
