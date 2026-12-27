#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PROJECT="${E2E_COMPOSE_PROJECT:-iter13-library-loans-e2e}"
COMPOSE_ARGS=(
  -p "$PROJECT"
  -f "${ROOT_DIR}/infra/local/compose.yaml"
  -f "${ROOT_DIR}/infra/e2e/compose.override.yaml"
)

export E2E_API_PORT="${E2E_API_PORT:-19310}"
export E2E_DB_PORT="${E2E_DB_PORT:-19311}"
export E2E_NATS_PORT="${E2E_NATS_PORT:-19312}"
export E2E_NATS_MONITOR_PORT="${E2E_NATS_MONITOR_PORT:-19313}"
export E2E_API_URL="${E2E_API_URL:-http://127.0.0.1:${E2E_API_PORT}}"
export E2E_DB_DSN="${E2E_DB_DSN:-postgres://app_ro:${APP_RO_PASSWORD:-localdev-ro}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB:-library_loans}?sslmode=disable}"
export E2E_ADMIN_DB_DSN="${E2E_ADMIN_DB_DSN:-postgres://${POSTGRES_USER:-postgres}:${POSTGRES_PASSWORD:-localdev-admin}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB:-library_loans}?sslmode=disable}"
export E2E_NATS_URL="${E2E_NATS_URL:-nats://127.0.0.1:${E2E_NATS_PORT}}"
export E2E_CANARY="${E2E_CANARY:-CANARY-E2E-$(date +%s)-$$}"

# Ephemeral per-run cryptographic secrets (never hardcoded).
export E2E_JWT_SECRET="${E2E_JWT_SECRET:-$(openssl rand -hex 32)}"
export E2E_BLIND_INDEX_SECRET="${E2E_BLIND_INDEX_SECRET:-$(openssl rand -hex 32)}"
KEK_B64="$(openssl rand -base64 32)"
export E2E_KEK_RING_JSON="${E2E_KEK_RING_JSON:-{\"e2e-k1\":\"${KEK_B64}\"}}"

PATRON_ID="$(python3 -c 'import uuid; print(uuid.uuid4())')"
OTHER_PATRON_ID="$(python3 -c 'import uuid; print(uuid.uuid4())')"

make_jwt() {
  local sub="$1"
  local role="$2"
  python3 - "$E2E_JWT_SECRET" "$sub" "$role" <<'PY'
import base64, hashlib, hmac, json, sys, time
secret, sub, role = sys.argv[1], sys.argv[2], sys.argv[3]
def b64u(b): return base64.urlsafe_b64encode(b).rstrip(b"=").decode()
hdr = b64u(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
pay = b64u(json.dumps({
    "sub": sub,
    "roles": [role],
    "iss": "library-loans",
    "aud": "library-loans-api",
    "exp": int(time.time()) + 3600,
}, separators=(",", ":")).encode())
sig = b64u(hmac.new(secret.encode(), f"{hdr}.{pay}".encode(), hashlib.sha256).digest())
print(f"{hdr}.{pay}.{sig}")
PY
}

LIB_TOKEN="$(make_jwt "librarian-e2e" "librarian")"
PATRON_TOKEN="$(make_jwt "$PATRON_ID" "patron")"
OTHER_PATRON_TOKEN="$(make_jwt "$OTHER_PATRON_ID" "patron")"
AUDITOR_TOKEN="$(make_jwt "auditor-e2e" "auditor")"

shopt -s nullglob
SUITES=("${ROOT_DIR}/testing/e2e/venom/"*.yml)
shopt -u nullglob
if [[ ${#SUITES[@]} -eq 0 ]]; then
  echo "error: no Venom E2E suites found under testing/e2e/venom/*.yml" >&2
  exit 1
fi

VENOM_OUT_DIR="$(mktemp -d "${TMPDIR:-/tmp}/library-loans-venom.XXXXXX")"

cleanup() {
  rm -rf "$VENOM_OUT_DIR" >/dev/null 2>&1 || true
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
docker compose "${COMPOSE_ARGS[@]}" up --build --wait

venom run "${SUITES[@]}" \
  --output-dir "$VENOM_OUT_DIR" \
  --var "base_url=${E2E_API_URL}" \
  --var "db_dsn=${E2E_DB_DSN}" \
  --var "admin_db_dsn=${E2E_ADMIN_DB_DSN}" \
  --var "broker_url=${E2E_NATS_URL}" \
  --var "compose_project=${PROJECT}" \
  --var "compose_file_local=${ROOT_DIR}/infra/local/compose.yaml" \
  --var "compose_file_override=${ROOT_DIR}/infra/e2e/compose.override.yaml" \
  --var "canary=${E2E_CANARY}" \
  --var "patron_id=${PATRON_ID}" \
  --var "other_patron_id=${OTHER_PATRON_ID}" \
  --var "lib_token=${LIB_TOKEN}" \
  --var "patron_token=${PATRON_TOKEN}" \
  --var "other_patron_token=${OTHER_PATRON_TOKEN}" \
  --var "auditor_token=${AUDITOR_TOKEN}"
