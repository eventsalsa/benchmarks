#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PROJECT="${E2E_COMPOSE_PROJECT:-iter13-treasury-ledger-e2e}"
COMPOSE_ARGS=(
  -p "$PROJECT"
  -f "${REPO_ROOT}/infra/local/compose.yaml"
  -f "${REPO_ROOT}/infra/e2e/compose.override.yaml"
)

export E2E_DB_PORT="${E2E_DB_PORT:-19210}"
export E2E_API_PORT="${E2E_API_PORT:-19211}"
export E2E_NATS_PORT="${E2E_NATS_PORT:-19212}"
export E2E_NATS_MON_PORT="${E2E_NATS_MON_PORT:-19213}"
export E2E_MOCK_EXT_PORT="${E2E_MOCK_EXT_PORT:-19214}"
export E2E_API_URL="http://127.0.0.1:${E2E_API_PORT}"
export E2E_NATS_MON_URL="http://127.0.0.1:${E2E_NATS_MON_PORT}"
export E2E_MOCK_EXT_URL="http://127.0.0.1:${E2E_MOCK_EXT_PORT}"
export JWT_SECRET="${JWT_SECRET:-local-dev-jwt-hs256-secret-0123456789}"
export WEBHOOK_SIGNING_SECRET="${WEBHOOK_SIGNING_SECRET:-local-dev-webhook-secret-0123456789}"

cleanup() {
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker compose "${COMPOSE_ARGS[@]}" up --build --wait

# Wait for worker runtime readiness (consumer daemons + NATS subscriber router).
for _ in $(seq 1 30); do
  if docker compose "${COMPOSE_ARGS[@]}" logs --no-color worker | grep -q "worker runtime ready"; then
    break
  fi
  sleep 1
done
docker compose "${COMPOSE_ARGS[@]}" logs --no-color worker | grep -q "worker runtime ready"

# Generate real HS256 JWT tokens using python3 (zero test bypasses in API).
mint_jwt() {
  local sub="$1"
  local role="$2"
  python3 - "$JWT_SECRET" "$sub" "$role" <<'PY'
import base64, hashlib, hmac, json, sys, time
secret, sub, role = sys.argv[1].encode(), sys.argv[2], sys.argv[3]
def b64u(b): return base64.urlsafe_b64encode(b).rstrip(b"=").decode()
hdr = b64u(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
pay = b64u(json.dumps({"sub": sub, "role": role, "exp": int(time.time()) + 3600}, separators=(",", ":")).encode())
sig = b64u(hmac.new(secret, f"{hdr}.{pay}".encode(), hashlib.sha256).digest())
print(f"{hdr}.{pay}.{sig}")
PY
}

OP_JWT="$(mint_jwt "e2e-operator" "treasury_operator")"
APPROVER_JWT="$(mint_jwt "e2e-approver" "treasury_approver")"
SAME_SUB_APPROVER_JWT="$(mint_jwt "e2e-operator" "treasury_approver")"
VIEWER_JWT="$(mint_jwt "e2e-viewer" "finance_viewer")"

venom run "${REPO_ROOT}"/testing/e2e/venom/*.yml \
  --var "repo_root=${REPO_ROOT}" \
  --var "base_url=${E2E_API_URL}" \
  --var "nats_mon_url=${E2E_NATS_MON_URL}" \
  --var "mock_ext_url=${E2E_MOCK_EXT_URL}" \
  --var "nats_url=nats://127.0.0.1:${E2E_NATS_PORT}" \
  --var "compose_project=${PROJECT}" \
  --var "operator_jwt=${OP_JWT}" \
  --var "approver_jwt=${APPROVER_JWT}" \
  --var "same_sub_approver_jwt=${SAME_SUB_APPROVER_JWT}" \
  --var "viewer_jwt=${VIEWER_JWT}" \
  --var "webhook_secret=${WEBHOOK_SIGNING_SECRET}"
