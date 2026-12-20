> **Language**: **English** | [简体中文](development-principles.zh-CN.md)

# OpsDock · Development Principles & Engineering Standards

> This document defines the non-negotiable engineering redlines and delivery standards for OpsDock, applying equally to human contributors and AI coding assistants.

## 1. UI Prototype-First Principle (Mandatory Gate)

> **Any task introducing a new UI page, major layout redesign, or new Web/Desktop/Mobile user workflow MUST first produce a clickable prototype and pass a documented rationality review BEFORE writing production UI code.**

Required workflow (see [`ADR-0002`](decisions/0002-ui-prototype-first.md)):

1. **Prototype Design & Archiving**:
   - Before touching `apps/web`, `apps/desktop`, `apps/mobile`, or `packages/ui`, create or update a self-contained, zero-dependency interactive HTML prototype under [`docs/design/prototypes/`](design/prototypes/README.md).
   - Every prototype must explicitly demonstrate: engineering information density, light/dark tokens, capability-driven visibility (`/api/v1/capabilities`), bilingual i18n behavior (`zh-CN` default / `en-US`), and high-risk safety friction (PROD banners, self-approval blocks, masked columns, read-only schema degradation, offline lockouts).
2. **Rationality Verification Record**:
   - Document the review outcome in [`docs/design/prototypes/rationality-review.md`](design/prototypes/rationality-review.md) covering layout clarity, anti-misoperation safeguards, capability gating, and degraded/offline states.
3. **Implementation & Parity Check**:
   - Production UI code must remain faithful to the approved prototype's structure and safety boundaries, backed by unit tests or Playwright browser E2E screenshots.

## 2. Bilingual Internationalization Standards

- **System / Product UI**: Supports Simplified Chinese (`zh-CN`) and English (`en-US`). **Default runtime locale is `zh-CN`**, with instant switching to `en-US` and 100% dictionary key parity enforced by automated tests.
- **Public Documentation & README**: Default Markdown files (`README.md`, `docs/**/*.md`) are written in **English** for international open-source accessibility, paired with synchronized Simplified Chinese companions (`*.zh-CN.md`).

## 3. Architectural Boundaries & Lightweight Kernel

- **Strict Unidirectional Dependencies**: `internal/kernel` must never import business modules, storage drivers, HTTP routers, or external SDKs; `internal/modules` must never import `database/sql`, `chi`, `sqlite`, `pgx`, `k8s.io/`, or branch on `Config.Profile == "local"/"server"` (enforced by `tests/arch/boundary_test.go`).
- **Zero-Side-Effect Disabled Plugins**: No `func init()` in `plugins/`. Disabled plugins must keep `FactoryCalls == 0`, zero connections, and zero goroutines.
- **Kubernetes Isolation**: `k8s.io/` imports are strictly confined to `plugins/deploy/kubernetes/`.
- **Minimal Build Trimming**: Optional integrations and P1 extensions use `//go:build !opsdock_minimal` so `opsdock-minimal` remains compact.

## 4. Consistency, Security & Contract-First Rules

- **Dual-Storage Parity**: Core and P1 persistence must work identically on SQLite (`local`) and PostgreSQL 16 (`server`), verified by dual-storage contract tests.
- **Contract-First Zero Drift**: Update `api/openapi.yaml` first, regenerate `@opsdock/sdk`, and pass `./scripts/check-codegen.sh` (sqlc zero-diff + SDK zero-drift) before committing.
- **Zero Plaintext Secrets & Zero Auto-Replay**: DSNs and external tokens only accept `env:` or `file:` references; logs and audit entries are scrubbed; non-idempotent `RESULT_UNKNOWN` operations never auto-replay.
- **Server-Side Authority**: Frontend capability gating hides unavailable controls, while the Go server enforces Casbin policies, workspace/target scope, and approval digest binding on every request.

## 5. Small Feature-Scoped Commits & Milestone Release Packaging

- Split every change into small, self-contained, buildable Git commits (`docs(design): ...`, `feat(<scope>): ...`, `fix(<scope>): ...`, `test(<scope>): ...`, `ci(<scope>): ...`, `docs(<scope>): ...`) so the evolution chain remains clean and auditable.
- After completing each usable milestone version, run full self-verification (`./scripts/check-codegen.sh`, Playwright E2E, and Docker integration tests where applicable), push `main`, cut a SemVer tag (`vX.Y.Z`), and confirm both GitHub Actions CI and full-platform Release packaging complete green.
- Never modify or delete the read-only handoff baseline under `docs/opsdock-handoff/`.
