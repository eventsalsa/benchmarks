#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PROJECT="${E2E_COMPOSE_PROJECT:-iter14-library-loans-e2e}"

COMPOSE_ARGS=(
  -p "$PROJECT"
  -f "${ROOT_DIR}/infra/local/compose.yaml"
  -f "${ROOT_DIR}/infra/e2e/compose.override.yaml"
)

export E2E_DB_PORT="${E2E_DB_PORT:-19310}"
export E2E_BROKER_PORT="${E2E_BROKER_PORT:-19311}"
export E2E_BROKER_MONITOR_PORT="${E2E_BROKER_MONITOR_PORT:-19312}"
export E2E_API_PORT="${E2E_API_PORT:-19313}"
export E2E_API_URL="http://127.0.0.1:${E2E_API_PORT}"
export E2E_BROKER_URL="nats://127.0.0.1:${E2E_BROKER_PORT}"
export E2E_BROKER_MONITOR_URL="http://127.0.0.1:${E2E_BROKER_MONITOR_PORT}"
export E2E_DB_ADMIN_DSN="${E2E_DB_ADMIN_DSN:-postgres://${POSTGRES_USER:-postgres}:${POSTGRES_PASSWORD:-postgres-local-only}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB:-library_loans}?sslmode=disable}"

# Ephemeral per-run cryptographic material (never hardcoded).
export AUTH_SIGNING_KEY="${AUTH_SIGNING_KEY:-$(openssl rand -hex 32)}"
export ENCRYPTION_KEK="${ENCRYPTION_KEK:-$(openssl rand -base64 32)}"
export BLIND_INDEX_KEY="${BLIND_INDEX_KEY:-$(openssl rand -base64 32)}"

# Deterministic test UUIDs for caller JWT scoping.
PATRON_A_ID="11111111-1111-4111-8111-111111111111"
PATRON_B_ID="22222222-2222-4222-8222-222222222222"

mint_jwt() {
  local sub="$1"
  local role="$2"
  local key="$AUTH_SIGNING_KEY"
  python3 - "$sub" "$role" "$key" <<'PY'
import base64, hashlib, hmac, json, sys, time
sub, role, key = sys.argv[1], sys.argv[2], sys.argv[3].encode()
b64 = lambda b: base64.urlsafe_b64encode(b).rstrip(b"=").decode()
hdr = b64(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
pay = b64(json.dumps({"sub": sub, "role": role, "exp": int(time.time()) + 3600}, separators=(",", ":")).encode())
sig = b64(hmac.new(key, f"{hdr}.{pay}".encode(), hashlib.sha256).digest())
print(f"{hdr}.{pay}.{sig}")
PY
}

MANAGER_ID="manager-e2e"
MANAGER_TOKEN="$(mint_jwt "$MANAGER_ID" "manager")"
LIBRARIAN_TOKEN="$(mint_jwt "librarian-e2e" "librarian")"
PATRON_A_TOKEN="$(mint_jwt "$PATRON_A_ID" "patron")"
PATRON_B_TOKEN="$(mint_jwt "$PATRON_B_ID" "patron")"

cleanup() {
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker compose "${COMPOSE_ARGS[@]}" up --build --wait

# Allow worker to finish subscribing to JetStream before tests publish traffic.
sleep 2

venom run "${ROOT_DIR}"/testing/e2e/venom/*.yml \
  --var "backend_dir=${ROOT_DIR}/services/backend" \
  --var "base_url=${E2E_API_URL}" \
  --var "broker_url=${E2E_BROKER_URL}" \
  --var "broker_monitor_url=${E2E_BROKER_MONITOR_URL}" \
  --var "db_admin_dsn=${E2E_DB_ADMIN_DSN}" \
  --var "compose_project=${PROJECT}" \
  --var "manager_id=${MANAGER_ID}" \
  --var "manager_token=${MANAGER_TOKEN}" \
  --var "librarian_token=${LIBRARIAN_TOKEN}" \
  --var "patron_a_id=${PATRON_A_ID}" \
  --var "patron_a_token=${PATRON_A_TOKEN}" \
  --var "patron_b_id=${PATRON_B_ID}" \
  --var "patron_b_token=${PATRON_B_TOKEN}" \
  --var "canary_email=CANARY-E2E-EMAIL-9942@secret.example" \
  --var "canary_phone=CANARY-E2E-PHONE-555-8877" \
  --var "canary_address=CANARY-E2E-ADDR-77-VAULT-ST"
