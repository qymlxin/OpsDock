> **语言**: [English](local-quickstart.md) | **简体中文**

# 本地快速启动指南

1. **构建二进制**：
   ```bash
   go build -o bin/opsdock ./cmd/opsdock
   ```
2. **校验配置（无副作用）**：
   ```bash
   ./bin/opsdock config check --config configs/local.yaml
   ./bin/opsdock plugins list --config configs/local.yaml
   ```
3. **启动实例**：
   ```bash
   ./bin/opsdock start --config configs/local.yaml
   ```
   启动后从 `<dataDir>/pairing.token`（权限 `0600`）读取一次性配对码，调用 `POST /api/v1/pairing/exchange` 换取会话令牌。
4. **运行 Web 工作台**：
   ```bash
   pnpm --filter @opsdock/web build
   ./bin/opsdock start --config configs/local.yaml --listen 127.0.0.1:8080
   ```
   配置 `http.staticDir: "./apps/web/dist"` 即可同源访问。
