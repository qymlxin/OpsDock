> **Language**: **English** | [简体中文](0002-ui-prototype-first.zh-CN.md)

# ADR-0002: UI Prototype-First Design & Archiving Gate

- **Status**: Accepted
- **Date**: 2026-12-20
- **Related**: [`docs/development-principles.md`](../development-principles.md), [`docs/design/prototypes/README.md`](../design/prototypes/README.md)

## Context

OpsDock is a high-safety operations control plane spanning Web (P0/P1), Desktop (Tauri 2), and Mobile (React Native). Coding UI screens directly without prototyping risks missing critical anti-misoperation friction (PROD warnings, self-approval blocks, masked SQL columns, read-only schema degradation, mobile offline locks) and causes layout drift across clients.

## Decision

Adopt **UI Prototype-First** as a mandatory engineering gate:

1. Before writing production code for any new UI screen, major layout change, or new interactive workflow across Web, Desktop, or Mobile, create or update an interactive self-contained HTML prototype archived in `docs/design/prototypes/`.
2. Complete a rationality review in `docs/design/prototypes/rationality-review.md` verifying at least:
   - Engineering information density and clarity
   - High-risk safety friction
   - Capability-driven visibility (`/api/v1/capabilities`)
   - Bilingual i18n (`zh-CN` default / `en-US`)
   - Degraded, offline, and cross-instance isolation states
3. All existing Web P0/P1, Desktop, and Mobile UIs have been retrofitted with interactive prototypes, headless Chrome preview captures, and a signed-off rationality review under `docs/design/prototypes/`.

## Consequences

- **Benefits**: UX and safety edge cases are caught before coding; contributors and AI assistants share a visual ground truth.
- **Trade-off**: Small upfront prototyping effort per UI change in exchange for lower rework and stronger operational safety.
