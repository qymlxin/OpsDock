# Engineering Standards, SemVer 2.0.0 & Contributing

All human contributors and AI coding agents follow the engineering standards defined in `AGENTS.md` and `docs/development-principles.md`.

## 1. Mandatory UI Prototype-First Gate (`ADR-0002`)

Before introducing or redesigning any Web, Desktop, Mobile, or Docs UI screen:
1. Build or update a zero-dependency interactive HTML prototype in `docs/design/prototypes/`.
2. Capture a headless Chrome visual preview in `docs/design/prototypes/previews/`.
3. Record layout, safety friction, capability gating, and bilingual verification in `docs/design/prototypes/rationality-review.md`.

## 2. SemVer 2.0.0 Versioning & Conventional Commits

| Level | Tag Format | Trigger | Upgrade Promise |
| --- | --- | --- | --- |
| **MAJOR** | `vX.0.0` | Breaking OpenAPI / Plugin SDK / CLI / DB changes or GA freeze (`v1.0.0`) | Migration guide provided |
| **MINOR** | `vX.Y.0` | Backward-compatible features, editions, UX upgrades, additive DB migrations | Smooth in-place upgrade |
| **PATCH** | `vX.Y.Z` | Bug fixes, CVE security patches, CI/packaging hotfixes | **Zero new features, zero new DB migrations** |

Commit prefixes map directly to releases: `fix:` / `perf:` / `security:` → `PATCH`; `feat:` → `MINOR`; `feat!:` / `BREAKING CHANGE:` → `MAJOR`.

## 3. Pre-Push Verification Commands

```bash
./scripts/check-codegen.sh             # sqlc + SDK zero-drift + 13 Go pkgs + Web + Rust 4/4
pnpm --filter @opsdock/web e2e         # Real Chrome Playwright full-journey E2E
pnpm docs:build                        # Verify VitePress official website & docs build cleanly
```
