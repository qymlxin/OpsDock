#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

echo "=== 1. sqlc zero-diff check ==="
sqlc generate
git diff --exit-code internal/adapters/storage/sqlite/sqlcgen internal/adapters/storage/postgres/sqlcgen

echo "=== 2. OpenAPI TypeScript SDK zero-diff check ==="
pnpm sdk:check

echo "=== 3. Go readonly build & full test suite ==="
go build -mod=readonly ./...
go test -mod=readonly -count=1 ./...

echo "=== 4. Minimal binary build check ==="
go build -tags opsdock_minimal -o bin/opsdock-minimal ./cmd/opsdock

echo "=== 5. Frontend frozen-lockfile typecheck, test, build & boundary check ==="
pnpm install --frozen-lockfile
pnpm typecheck
pnpm test
pnpm build
pnpm check:boundaries

echo "=== 6. Desktop Rust shell tests ==="
(cd apps/desktop/src-tauri && cargo test)

echo "=== ARC-40 CLEAN REBUILD & CODEGEN CHECK: ALL PASS ==="
