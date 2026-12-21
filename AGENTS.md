> **Language**: **English** | [简体中文](AGENTS.zh-CN.md)

# OpsDock · AI & Contributor Engineering Guidelines (AGENTS.md)

Before modifying any code in this repository, read and follow these mandatory rules:

1. **Development Principles**: [`docs/development-principles.md`](docs/development-principles.md)
2. **UI Prototype-First Gate (Mandatory)**: [`docs/decisions/0002-ui-prototype-first.md`](docs/decisions/0002-ui-prototype-first.md)
   - **Any task adding or significantly modifying UI screens (Web / Desktop / Mobile) MUST first produce/update an interactive prototype in `docs/design/prototypes/` and document its rationality verification in `docs/design/prototypes/rationality-review.md` BEFORE writing production UI code.**
3. **Bilingual Policy**:
   - **System UI (Web / Desktop / Mobile)** supports both `zh-CN` and `en-US`, defaulting to `zh-CN`.
   - **Project Documentation & README** default to English (`*.md`) with Simplified Chinese companion files (`*.zh-CN.md`).
4. **Architectural Boundaries**:
   - Never violate `tests/arch/boundary_test.go` (`internal/kernel` zero business/driver imports, `internal/modules` zero `database/sql`/`chi`/`k8s.io/`, `plugins/` zero `func init()`).
   - Never modify or delete `docs/opsdock-handoff/`.
5. **SemVer 2.0.0, Commit, Verification & Release Workflow**:
   - Follow the SemVer 2.0.0 versioning rules (`PATCH` = bug/security/CI fixes only with zero new features or DB migrations; `MINOR` = backward-compatible features/UX/editions; `MAJOR` = GA freeze `v1.0.0` or breaking contract changes) and [`docs/roadmap.md`](docs/roadmap.md).
   - Split changes finely into **one small, single-concern, independently buildable Git commit per sub-feature or layer** (e.g., separate commits for prototype/design, config engine, presets, ports/contracts, authz, storage per driver, each API module, OpenAPI/SDK, i18n, each UI panel, unit/integration tests, E2E, and docs) using Conventional Commits (`docs(design)`, `feat(<sub-feature>)`, `fix(<scope>)`, `refactor(<scope>)`, `test(<scope>)`, `ci(<scope>)`, `docs(<scope>)`) — never bundle multiple unrelated sub-features into one large commit.
   - Run `./scripts/check-codegen.sh` (plus relevant Docker/Playwright verification) before pushing to verify sqlc, OpenAPI SDK, Go, Frontend, and Desktop Rust tests all pass.
   - Cut and verify a SemVer GitHub Release tag (`vX.Y.Z`) whenever a usable milestone version is completed, ensuring CI and full-platform release packaging pass green.
