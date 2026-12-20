> **语言**: [English](client-builds.md) | **简体中文**

# 多端构建指南

## Web 工作台（`apps/web`）

```bash
pnpm install --frozen-lockfile
pnpm sdk:check
pnpm --filter @opsdock/web build
```
产物位于 `apps/web/dist/`。

## Tauri 2 桌面端（`apps/desktop`）

```bash
go build -o apps/desktop/src-tauri/binaries/opsdock-aarch64-apple-darwin ./cmd/opsdock
cd apps/desktop/src-tauri && cargo test && cargo build --release
```
- **macOS arm64**：已实测 Rust 宿主壳 3/3 单元测试（含真实 Go sidecar 握手、纯远端零 sidecar、仅回收自有进程）及 release 构建。
- **Windows / Linux**：待在对应目标系统执行打包验证。

## 移动端（`apps/mobile`）

```bash
pnpm --filter @opsdock/mobile typecheck
pnpm --filter @opsdock/mobile test
```
- **业务控制器与安全契约**：已通过 TypeScript strict 与 Vitest 3/3 测试（ARC-16 / ARC-36）。
- **Android / iOS 原生运行**：待在已启动 Android AVD 与完整 Xcode 环境下执行真机/模拟器打包验收。
