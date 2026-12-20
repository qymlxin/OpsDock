#!/usr/bin/env bash
set -euo pipefail

# Verify OpsDock M0 end-to-end against a clean isolated temporary directory using the real compiled binary.
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
BIN="${ROOT}/bin/opsdock"
TMP="$(mktemp -d)"
trap 'kill ${PID:-} 2>/dev/null || true; rm -rf "${TMP}"' EXIT

go build -o "${BIN}" "${ROOT}/cmd/opsdock"

export OPSDOCK_INSTANCE_ID="verify-m0-cli"
export OPSDOCK_STORAGE_DATA_DIR="${TMP}/data"
export OPSDOCK_HTTP_LISTEN="127.0.0.1:18765"

"${BIN}" config check --config "${ROOT}/configs/m0-local.yaml" > "${TMP}/config.json"
grep -q '"status": "ok"' "${TMP}/config.json"
grep -q '"verify-m0-cli"' "${TMP}/config.json"

"${BIN}" start --config "${ROOT}/configs/m0-local.yaml" > "${TMP}/stdout.log" 2> "${TMP}/stderr.log" &
PID=$!

for _ in $(seq 1 30); do
  if curl -sf "http://127.0.0.1:18765/health/ready" > /dev/null; then break; fi
  sleep 0.1
done

CODE="$(cat "${TMP}/data/pairing.token")"
TOKEN="$(curl -sf -X POST "http://127.0.0.1:18765/api/v1/pairing/exchange" \
  -H "Content-Type: application/json" \
  -d "{\"pairingCode\":\"${CODE}\",\"workspaceId\":\"personal\"}" | python3 -c "import sys,json; print(json.load(sys.stdin)['token'])")"

curl -sf -H "Authorization: Bearer ${TOKEN}" -X POST "http://127.0.0.1:18765/api/v1/services" \
  -H "Content-Type: application/json" \
  -d '{"id":"order-api","name":"order-api","projectId":"proj-order","owner":"team-order"}' > /dev/null

curl -sf -H "Authorization: Bearer ${TOKEN}" -X POST "http://127.0.0.1:18765/api/v1/targets" \
  -H "Content-Type: application/json" \
  -d '{"id":"T-DEMO-A","name":"Demo A","projectId":"proj-order","serviceId":"order-api","environment":"demo"}' > /dev/null

curl -sf -H "Authorization: Bearer ${TOKEN}" -X POST "http://127.0.0.1:18765/api/v1/targets" \
  -H "Content-Type: application/json" \
  -d '{"id":"T-DEMO-B","name":"Demo B","projectId":"proj-order","serviceId":"order-api","environment":"demo"}' > /dev/null

# Restart and confirm persistence
kill "${PID}" && wait "${PID}" 2>/dev/null || true
"${BIN}" start --config "${ROOT}/configs/m0-local.yaml" > "${TMP}/stdout2.log" 2> "${TMP}/stderr2.log" &
PID=$!

for _ in $(seq 1 30); do
  if curl -sf "http://127.0.0.1:18765/health/ready" > /dev/null; then break; fi
  sleep 0.1
done

TARGETS="$(curl -sf -H "Authorization: Bearer ${TOKEN}" "http://127.0.0.1:18765/api/v1/targets")"
echo "${TARGETS}" | grep -q "T-DEMO-A"
echo "${TARGETS}" | grep -q "T-DEMO-B"

echo "M0 CLI verification PASS"
