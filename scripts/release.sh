#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo 'v0.1.0')}"
TARGETS="${TARGETS:-linux/amd64 linux/arm64 darwin/arm64 darwin/amd64 windows/amd64}"
SKIP_WEB="${SKIP_WEB:-0}"
SKIP_SMOKE="${SKIP_SMOKE:-0}"

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version)
      VERSION="$2"
      shift 2
      ;;
    --targets)
      TARGETS="$2"
      shift 2
      ;;
    --skip-web)
      SKIP_WEB=1
      shift
      ;;
    --skip-smoke)
      SKIP_SMOKE=1
      shift
      ;;
    -h|--help)
      echo "Usage: ./scripts/release.sh [--version v0.1.0] [--targets 'linux/amd64 darwin/arm64'] [--skip-web] [--skip-smoke]"
      exit 0
      ;;
    *)
      echo "Unknown flag: $1" >&2
      exit 2
      ;;
  esac
done

OUT_DIR="${ROOT}/dist/release/${VERSION}"
rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"

echo "=== OpsDock Release Packaging (${VERSION}) ==="

if [[ "${SKIP_WEB}" != "1" ]]; then
  echo "--- Building Web UI (@opsdock/web) ---"
  pnpm --filter @opsdock/web build
fi

if [[ ! -f "${ROOT}/apps/web/dist/index.html" ]]; then
  echo "ERROR: apps/web/dist/index.html missing. Build web first." >&2
  exit 1
fi

echo "--- Packaging standalone Web bundle ---"
tar -C "${ROOT}/apps/web/dist" -czf "${OUT_DIR}/opsdock-web-${VERSION}.tar.gz" .

if [[ "${SKIP_WEB}" != "1" && -d "${ROOT}/apps/docs" ]]; then
  echo "--- Building & Packaging Official Website + Bilingual Docs Portal (@opsdock/docs) ---"
  DOCS_BASE="/" pnpm --filter @opsdock/docs build
  tar -C "${ROOT}/apps/docs/src/.vitepress/dist" -czf "${OUT_DIR}/opsdock-docs-${VERSION}.tar.gz" .
fi

LDFLAGS="-s -w -X example.com/opsdock/internal/kernel.Version=${VERSION}"

for target in ${TARGETS}; do
  GOOS="${target%/*}"
  GOARCH="${target#*/}"
  EXT=""
  if [[ "${GOOS}" == "windows" ]]; then
    EXT=".exe"
  fi

  echo "--- Building opsdock (${GOOS}/${GOARCH}) ---"
  STAGE="${OUT_DIR}/stage-${GOOS}-${GOARCH}/opsdock-${VERSION}-${GOOS}-${GOARCH}"
  mkdir -p "${STAGE}/configs" "${STAGE}/web"

  CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" \
    go build -mod=readonly -trimpath -ldflags "${LDFLAGS}" \
    -o "${STAGE}/opsdock${EXT}" ./cmd/opsdock

  CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" \
    go build -mod=readonly -trimpath -tags opsdock_minimal -ldflags "${LDFLAGS}" \
    -o "${STAGE}/opsdock-minimal${EXT}" ./cmd/opsdock

  cp -R "${ROOT}/apps/web/dist/." "${STAGE}/web/"
  cp "${ROOT}/configs/"*.yaml "${STAGE}/configs/"
  if [[ -d "${ROOT}/configs/editions" ]]; then
    mkdir -p "${STAGE}/configs/editions"
    cp "${ROOT}/configs/editions/"*.yaml "${STAGE}/configs/editions/"
  fi
  cp "${ROOT}/README.md" "${ROOT}/README.zh-CN.md" "${STAGE}/"

  ARCHIVE_BASE="opsdock-${VERSION}-${GOOS}-${GOARCH}"
  if [[ "${GOOS}" == "windows" ]]; then
    (cd "${OUT_DIR}/stage-${GOOS}-${GOARCH}" && zip -qr "${OUT_DIR}/${ARCHIVE_BASE}.zip" "${ARCHIVE_BASE}")
  else
    tar -C "${OUT_DIR}/stage-${GOOS}-${GOARCH}" -czf "${OUT_DIR}/${ARCHIVE_BASE}.tar.gz" "${ARCHIVE_BASE}"
  fi
  rm -rf "${OUT_DIR}/stage-${GOOS}-${GOARCH}"
done

# Smoke-test the extracted host-platform release archive if present
HOST_OS="$(go env GOOS)"
HOST_ARCH="$(go env GOARCH)"
HOST_ARCHIVE="${OUT_DIR}/opsdock-${VERSION}-${HOST_OS}-${HOST_ARCH}.tar.gz"
if [[ "${SKIP_SMOKE}" != "1" && -f "${HOST_ARCHIVE}" ]]; then
  echo "--- Smoke-testing extracted release archive (${HOST_OS}/${HOST_ARCH}) ---"
  SMOKE_DIR="$(mktemp -d)"
  trap 'rm -rf "${SMOKE_DIR}"' EXIT
  tar -C "${SMOKE_DIR}" -xzf "${HOST_ARCHIVE}"
  REL_ROOT="${SMOKE_DIR}/opsdock-${VERSION}-${HOST_OS}-${HOST_ARCH}"
  "${REL_ROOT}/opsdock" version | grep -F "${VERSION}"
  "${REL_ROOT}/opsdock" config check --config "${REL_ROOT}/configs/local.yaml" >/dev/null
  "${REL_ROOT}/opsdock" config check --config "${REL_ROOT}/configs/p1-full.yaml" >/dev/null
  "${REL_ROOT}/opsdock" start --config "${REL_ROOT}/configs/local.yaml" --listen 127.0.0.1:18091 --data-dir "${SMOKE_DIR}/data" > "${SMOKE_DIR}/server.log" 2>&1 &
  SPID=$!
  for _ in $(seq 1 30); do
    if curl -sf http://127.0.0.1:18091/health/ready >/dev/null 2>&1; then
      break
    fi
    sleep 0.2
  done
  curl -sf http://127.0.0.1:18091/health/ready | grep -q '"ready"'
  curl -sf http://127.0.0.1:18091/ | grep -qi "<!doctype html"
  kill "${SPID}" 2>/dev/null || true
  wait "${SPID}" 2>/dev/null || true
  echo "Release archive smoke test PASS (API /health/ready + embedded ./web SPA served at /)."
fi

echo "--- Generating SHA256SUMS.txt ---"
(
  cd "${OUT_DIR}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum opsdock-* > SHA256SUMS.txt
  else
    shasum -a 256 opsdock-* > SHA256SUMS.txt
  fi
)

echo "=== Release artifacts ready in ${OUT_DIR} ==="
ls -lh "${OUT_DIR}"
