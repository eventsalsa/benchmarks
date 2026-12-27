#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT_DIR"

PROJECT="${E2E_COMPOSE_PROJECT:-iter14-clinic-queue-e2e}"
COMPOSE_ARGS=(
  -p "$PROJECT"
  -f infra/local/compose.yaml
  -f infra/e2e/compose.override.yaml
)

export E2E_POSTGRES_PORT="${E2E_POSTGRES_PORT:-19120}"
export E2E_NATS_PORT="${E2E_NATS_PORT:-19121}"
export E2E_NATS_MONITOR_PORT="${E2E_NATS_MONITOR_PORT:-19122}"
export E2E_API_PORT="${E2E_API_PORT:-19130}"
export POSTGRES_DB="${POSTGRES_DB:-clinic_queue}"
export APP_RW_PASSWORD="${APP_RW_PASSWORD:-local-app-rw-password}"
export APP_RO_PASSWORD="${APP_RO_PASSWORD:-local-app-ro-password}"
export RECEPTION_WORKER_PASSWORD="${RECEPTION_WORKER_PASSWORD:-local-reception-worker-password}"
export CONSULTATIONS_WORKER_PASSWORD="${CONSULTATIONS_WORKER_PASSWORD:-local-consultations-worker-password}"
export JWT_SIGNING_KEY="${JWT_SIGNING_KEY:-e2e-jwt-signing-secret-must-be-at-least-32-bytes}"
export JWT_ISSUER="${JWT_ISSUER:-clinic-queue}"
export JWT_AUDIENCE="${JWT_AUDIENCE:-clinic-queue-api}"
export E2E_CANARY="CANARY-E2E-$(date +%s)-$$"
VENOM_OUT="$(mktemp -d)"

E2E_API_URL="http://127.0.0.1:${E2E_API_PORT}"
E2E_NATS_MONITOR_URL="http://127.0.0.1:${E2E_NATS_MONITOR_PORT}"
E2E_DB_RW_DSN="postgres://app_rw:${APP_RW_PASSWORD}@127.0.0.1:${E2E_POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable"
E2E_DB_RO_DSN="postgres://app_ro:${APP_RO_PASSWORD}@127.0.0.1:${E2E_POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable"
E2E_REC_WORKER_DSN="postgres://reception_worker:${RECEPTION_WORKER_PASSWORD}@127.0.0.1:${E2E_POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable"
E2E_CON_WORKER_DSN="postgres://consultations_worker:${CONSULTATIONS_WORKER_PASSWORD}@127.0.0.1:${E2E_POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable"

mint_jwt() {
  local sub="$1" role="$2"
  python3 - "$JWT_SIGNING_KEY" "$JWT_ISSUER" "$JWT_AUDIENCE" "$sub" "$role" <<'PY'
import base64, hashlib, hmac, json, sys, time
secret, iss, aud, sub, role = sys.argv[1:]
def b64url(b): return base64.urlsafe_b64encode(b).rstrip(b"=").decode()
hdr = b64url(json.dumps({"alg": "HS256", "typ": "JWT"}, separators=(",", ":")).encode())
pay = b64url(json.dumps({"sub": sub, "role": role, "iss": iss, "aud": aud, "exp": int(time.time()) + 3600}, separators=(",", ":")).encode())
sig = b64url(hmac.new(secret.encode(), f"{hdr}.{pay}".encode(), hashlib.sha256).digest())
print(f"{hdr}.{pay}.{sig}")
PY
}

RECEPTIONIST_TOKEN="$(mint_jwt "e2e-receptionist-1" "Receptionist")"
CLINICIAN_TOKEN="$(mint_jwt "e2e-clinician-1" "Clinician")"
KIOSK_TOKEN="$(mint_jwt "e2e-kiosk-1" "Kiosk")"
PRIVACY_TOKEN="$(mint_jwt "e2e-privacy-1" "PrivacyOfficer")"
EXPIRES_FUTURE="$(python3 -c 'import datetime; print((datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(days=1)).strftime("%Y-%m-%dT%H:%M:%SZ"))')"

cleanup() {
  rm -rf "$VENOM_OUT" >/dev/null 2>&1 || true
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker compose "${COMPOSE_ARGS[@]}" up --build --wait

venom run --output-dir "$VENOM_OUT" testing/e2e/venom/*.yml \
  --var "base_url=${E2E_API_URL}" \
  --var "nats_port=${E2E_NATS_PORT}" \
  --var "nats_monitor_url=${E2E_NATS_MONITOR_URL}" \
  --var "db_rw_dsn=${E2E_DB_RW_DSN}" \
  --var "db_ro_dsn=${E2E_DB_RO_DSN}" \
  --var "rec_worker_dsn=${E2E_REC_WORKER_DSN}" \
  --var "con_worker_dsn=${E2E_CON_WORKER_DSN}" \
  --var "compose_project=${PROJECT}" \
  --var "compose_root=${ROOT_DIR}" \
  --var "canary=${E2E_CANARY}" \
  --var "receptionist_token=${RECEPTIONIST_TOKEN}" \
  --var "clinician_token=${CLINICIAN_TOKEN}" \
  --var "kiosk_token=${KIOSK_TOKEN}" \
  --var "privacy_token=${PRIVACY_TOKEN}" \
  --var "expires_future=${EXPIRES_FUTURE}"
