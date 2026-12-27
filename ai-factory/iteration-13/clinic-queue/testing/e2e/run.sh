#!/usr/bin/env bash
set -euo pipefail

PROJECT="iter13-clinic-queue-e2e"
COMPOSE_ARGS=(
  -p "$PROJECT"
  -f infra/local/compose.yaml
  -f infra/e2e/compose.override.yaml
)

export E2E_API_PORT="${E2E_API_PORT:-19110}"
export E2E_DB_PORT="${E2E_DB_PORT:-19111}"
export E2E_NATS_PORT="${E2E_NATS_PORT:-19112}"
export E2E_NATS_MONITOR_PORT="${E2E_NATS_MONITOR_PORT:-19113}"

export POSTGRES_DB="${POSTGRES_DB:-clinic_queue}"
export POSTGRES_USER="${POSTGRES_USER:-postgres}"
export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-$(openssl rand -hex 16)}"
export APP_MIGRATOR_PASSWORD="${APP_MIGRATOR_PASSWORD:-$(openssl rand -hex 16)}"
export APP_RW_PASSWORD="${APP_RW_PASSWORD:-$(openssl rand -hex 16)}"
export APP_RO_PASSWORD="${APP_RO_PASSWORD:-$(openssl rand -hex 16)}"
export RECEPTION_WORKER_PASSWORD="${RECEPTION_WORKER_PASSWORD:-$(openssl rand -hex 16)}"
export CONSULTATIONS_WORKER_PASSWORD="${CONSULTATIONS_WORKER_PASSWORD:-$(openssl rand -hex 16)}"

export AUTH_ISSUER="clinic-e2e"
export AUTH_AUDIENCE="clinic-queue"
export KEK_CURRENT_ID="k1"
export KEY_CACHE_TTL="5s"

MINTED="$(go -C services/backend run ../../testing/e2e/tools/main.go mint-keys "$AUTH_ISSUER" "$AUTH_AUDIENCE")"
export AUTH_PUBLIC_KEY_PEM="$(printf '%s' "$MINTED" | jq -r '.AUTH_PUBLIC_KEY_PEM')"
export KEK_RING_JSON="$(printf '%s' "$MINTED" | jq -r '.KEK_RING_JSON')"
export BLIND_INDEX_HMAC_KEY="$(printf '%s' "$MINTED" | jq -r '.BLIND_INDEX_HMAC_KEY')"
export KIOSK_CREDENTIAL_PEPPER="$(printf '%s' "$MINTED" | jq -r '.KIOSK_CREDENTIAL_PEPPER')"

RECEPTIONIST_TOKEN="$(printf '%s' "$MINTED" | jq -r '.RECEPTIONIST_TOKEN')"
KIOSK_TOKEN="$(printf '%s' "$MINTED" | jq -r '.KIOSK_TOKEN')"
CLINICIAN_TOKEN="$(printf '%s' "$MINTED" | jq -r '.CLINICIAN_TOKEN')"
PRIVACY_OFFICER_TOKEN="$(printf '%s' "$MINTED" | jq -r '.PRIVACY_OFFICER_TOKEN')"

E2E_API_URL="http://127.0.0.1:${E2E_API_PORT}"
E2E_DB_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB}?sslmode=disable"
E2E_NATS_URL="nats://127.0.0.1:${E2E_NATS_PORT}"
E2E_CANARY="CANARY-E2E-$(date +%s)-$$"
FUTURE_EXP="$(date -u -d '+1 hour' '+%Y-%m-%dT%H:%M:%SZ')"

cleanup() {
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker compose "${COMPOSE_ARGS[@]}" up --build --wait

REPO_ROOT="$(pwd)"

venom run testing/e2e/venom/*.yml \
  --output-dir /tmp/clinic-queue-venom \
  --var "repo_root=${REPO_ROOT}" \
  --var "base_url=${E2E_API_URL}" \
  --var "db_dsn=${E2E_DB_DSN}" \
  --var "nats_url=${E2E_NATS_URL}" \
  --var "compose_project=${PROJECT}" \
  --var "canary=${E2E_CANARY}" \
  --var "future_exp=${FUTURE_EXP}" \
  --var "receptionist_token=${RECEPTIONIST_TOKEN}" \
  --var "kiosk_token=${KIOSK_TOKEN}" \
  --var "clinician_token=${CLINICIAN_TOKEN}" \
  --var "privacy_officer_token=${PRIVACY_OFFICER_TOKEN}"
