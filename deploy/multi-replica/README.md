# OpsDock 多副本部署演练（2 API + 2 Scheduler + 2 Worker）

本目录提供两种复现方式：

1. **自动化 Go 多进程实测**（无需 Docker）：
   ```bash
   go test -v -count=1 ./tests/storage/... ./tests/m2/...
   ```
   测试在临时目录拉起真实 PostgreSQL 16 实例，并启动 6 个独立的 `opsdock` 操作系统进程（2 `api` + 2 `scheduler` + 2 `worker`）加 1 个不兼容插件版本的 worker，验证 ARC-07..12、ARC-32、ARC-33。

2. **Docker Compose 拓扑**（仅限测试/预演，`server-test.yaml`）：
   ```bash
   docker compose -f deploy/multi-replica/docker-compose.yml up --build
   ```

> 正式生产环境请使用 `configs/server.yaml`（强制 OIDC 身份与外部密钥引用，禁用 `test-identity` 与 `approval.sandbox`）。
