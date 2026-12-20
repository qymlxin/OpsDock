> **Language**: **English** | [简体中文](local-quickstart.zh-CN.md)

# Local Quickstart Guide

1. **Build the unified binary**:
   ```bash
   go build -o bin/opsdock ./cmd/opsdock
   ```
2. **Validate configuration (zero side effects)**:
   ```bash
   ./bin/opsdock config check --config configs/local.yaml
   ./bin/opsdock plugins list --config configs/local.yaml
   ```
3. **Start the local instance**:
   ```bash
   ./bin/opsdock start --config configs/local.yaml
   ```
   Read the one-time pairing code from `<dataDir>/pairing.token` (mode `0600`) and exchange it via `POST /api/v1/pairing/exchange` for a session token.
4. **Serve the built-in Web Workbench**:
   ```bash
   pnpm --filter @opsdock/web build
   ./bin/opsdock start --config configs/local.yaml --static-dir ./apps/web/dist --listen 127.0.0.1:8080
   ```
   When extracting a GitHub Release archive, `./web` beside the `opsdock` binary is auto-detected—no `--static-dir` flag is required.
   To try all P1 business modules locally (Hosts/Jobs, SQL Workbench, Temp Grants, Gateway, Built-in CI), pass `--config configs/p1-full.yaml`.
