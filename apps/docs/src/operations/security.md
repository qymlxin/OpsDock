# Production Security & Go-Live Checklist

Review every control below and confirm `GET /api/v1/system/readiness-report` reports `status: "ready"` before exposing a production instance.

## Security Baseline Checklist

| # | Control | Verification / Requirement |
| --- | --- | --- |
| 1 | **Identity & OIDC** | Use `identity.provider: oidc` with HTTPS Discovery/JWKS RS256. The `server` profile strictly rejects `test-identity` and plaintext secrets at startup (`ARC-21`). |
| 2 | **Zero Plaintext Secrets** | Supply all DSNs and third-party tokens exclusively via `env:` or `file:` references (`OPSDOCK_DATABASE_URL`, mounted K8s Secrets). Logs and audit records are automatically scrubbed. |
| 3 | **Scoped RBAC & No Self-Approval** | Assign least-privilege roles (`release_manager`, `approver`, `operator`, `auditor`, `viewer`) via the Visual RBAC Matrix; production approvals strictly forbid applicant self-approval. |
| 4 | **Edition Attack-Surface Minimization** | Run `personal` or `team` edition—or disable unneeded modules via the Edition Switchboard—so gated routes return `503 CAPABILITY_DISABLED` and disabled plugins keep `FactoryCalls == 0`. |
| 5 | **Rate Limiting & Defense Headers** | Configure `http.rateLimitPerMin` behind TLS termination. Every HTTP response includes `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy`, and `X-RateLimit-*` headers (`429 RATE_LIMITED`). |
| 6 | **Masked SQL & Audited Console** | Enforce Read-Only Masked SQL (`***MASKED***`), dual-approval DML tickets, and Audited Console destructive-command blocking (`rm -rf /`, `mkfs`, `DROP DATABASE`). |
| 7 | **Verified Backup & Restore Drill** | Test `opsdock backup` and `opsdock restore` (verifying `recovery_mode = true` dispatch lockout) in staging before production cutover. |
