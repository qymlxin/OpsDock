# Architecture Decision Records (ADRs)

OpsDock captures foundational architecture choices as immutable ADRs under `docs/decisions/`.

## ADR-0001: Technology Stack Baseline

- **Backend**: Single Go binary (`cmd/opsdock`), Chi v5 router, Goose migrations, sqlc codegen, Casbin RBAC, SQLite (`modernc.org/sqlite`, zero CGO) + PostgreSQL 16 (`pgx/v5`).
- **Contract**: OpenAPI 3.1.1 (`api/openapi.yaml`) generating `@opsdock/sdk` with automated zero-drift checks.
- **Clients**: React 18 + Vite + TanStack Query + Zustand (`apps/web`), Tauri 2 native desktop shell (`apps/desktop`), React Native 0.76 + Expo 52 (`apps/mobile`), and VitePress enterprise docs portal (`apps/docs`).
- **Rationale**: Maximizes single-binary portability (22 MB minimal / 77 MB full) while enforcing strict compile-time contract alignment across all four clients.

## ADR-0002: UI Prototype-First Gate

- **Decision**: Every new UI surface or major UX redesign must first produce a zero-dependency clickable HTML prototype in `docs/design/prototypes/` and pass a documented rationality review in `docs/design/prototypes/rationality-review.md`.
- **Rationale**: High-stakes operations interfaces require deliberate safety friction (`PROD` banners, self-approval blocks, masked SQL cells, destructive-command guards, offline read-only lockouts) validated before production implementation.
