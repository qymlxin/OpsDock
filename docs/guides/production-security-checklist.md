> **Language**: **English** | [简体中文](production-security-checklist.zh-CN.md)

# OpsDock · Production Security & Go-Live Checklist

Verify every item below (and inspect `GET /api/v1/system/readiness-report`) before exposing a production `server` deployment:

1. **Identity & Authentication**: Configure `identity.provider: oidc` with HTTPS issuer/JWKS (`server` profile strictly rejects `test-identity` and plaintext secrets).
2. **Zero Plaintext Credentials**: Pass `storage.dsnRef` and external integration secrets exclusively via `env:` or `file:` references (`OPSDOCK_DATABASE_URL`, mounted K8s Secrets).
3. **Least-Privilege RBAC & Approvals**: Assign scoped roles (`release_manager`, `approver`, `operator`, `auditor`, `viewer`) via Visual RBAC Matrix; enforce distinct approvers on production targets (self-approval blocked by server).
4. **Minimize Attack Surface via Tiered Editions**: Run `personal` or `team` edition—or disable unused plugins/features via the Edition Switchboard—so disabled capabilities return `503 CAPABILITY_DISABLED` and keep `FactoryCalls == 0`.
5. **Rate Limiting & Defense-in-Depth Headers**: Configure `http.rateLimitPerMin` behind TLS termination; confirm `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy` headers on responses.
6. **Audited Console & SQL Masking**: Use Read-Only Masked SQL Workbench for inspection (`***MASKED***`), dual-approval tickets for DML, and Audited Console (blocks destructive commands + records immutable transcripts).
7. **Backup & Restore Drill**: Schedule encrypted `pg_dump` backups and test `opsdock restore` in staging before go-live.
