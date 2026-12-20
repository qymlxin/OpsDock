> **Language**: **English** | [简体中文](client-builds.zh-CN.md)

# Cross-Client Build Guide

## Web Workbench (`apps/web`)

```bash
pnpm install --frozen-lockfile
pnpm sdk:check
pnpm --filter @opsdock/web build
```
Production static assets are written to `apps/web/dist/` (with lazy-loaded chunks `LazyDiffViewer` and `LazyP1Panels`).

## Tauri 2 Desktop App (`apps/desktop`)

```bash
TRIPLE="$(rustc -vV | awk '/host:/ {print $2}')"
mkdir -p apps/desktop/src-tauri/binaries
go build -o "apps/desktop/src-tauri/binaries/opsdock-${TRIPLE}" ./cmd/opsdock
cd apps/desktop/src-tauri && cargo test
pnpm --filter @opsdock/desktop build
```
- **macOS arm64**: Verified 4/4 Rust host tests (live Go sidecar handshake, remote zero-sidecar mode, owned-process-only cleanup, single-instance lock) and real `OpsDock.app` bundle (`85.79 MiB`).
- **Linux**: Verified in GitHub Actions CI (`cargo test` with staged Linux Go sidecar).
- **Windows**: Cross-compilation of the Go sidecar verified; native Tauri packaging pending Windows runner.

## Mobile App (`apps/mobile`, React Native / Expo)

```bash
pnpm --filter @opsdock/mobile typecheck
pnpm --filter @opsdock/mobile test
pnpm --filter @opsdock/mobile export:android
```
- Verified TypeScript strict checks, Vitest 3/3 safety contract tests (`ARC-16` / `ARC-36`), and Android Hermes bytecode export (`apps/mobile/dist-android/_expo/static/js/android/index-*.hbc`, `1.58 MB`).
- Live Android AVD emulator & full Xcode iOS device builds remain pending target environments.
