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
5. **Commit & Verification Workflow**:
   - Split changes cleanly into feature-scoped Git commits.
   - Run `./scripts/check-codegen.sh` before pushing to verify sqlc, OpenAPI SDK, Go, Frontend, and Desktop Rust tests all pass.
