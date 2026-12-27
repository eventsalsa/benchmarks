#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$REPO_ROOT"

PROJECT="${E2E_COMPOSE_PROJECT:-iter14-treasury-ledger-e2e}"
COMPOSE_ARGS=(
  -p "${PROJECT}"
  -f infra/local/compose.yaml
  -f infra/e2e/compose.override.yaml
)

# Isolated host ports strictly within 19200-19249 (E2E overlay uses 19220-19224)
export E2E_DB_PORT="${E2E_DB_PORT:-19220}"
export E2E_API_PORT="${E2E_API_PORT:-19221}"
export E2E_NATS_PORT="${E2E_NATS_PORT:-19222}"
export E2E_NATS_MONITOR_PORT="${E2E_NATS_MONITOR_PORT:-19223}"
export E2E_STUB_PORT="${E2E_STUB_PORT:-19224}"

# Ephemeral credentials scoped strictly to this disposable E2E stack
RUN_TOKEN="$(date +%s)-$$"
export POSTGRES_DB="${POSTGRES_DB:-treasury_ledger}"
export POSTGRES_USER="${POSTGRES_USER:-postgres}"
export POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-e2e-pg-${RUN_TOKEN}}"
export APP_MIGRATOR_PASSWORD="${APP_MIGRATOR_PASSWORD:-e2e-mig-${RUN_TOKEN}}"
export APP_RW_PASSWORD="${APP_RW_PASSWORD:-e2e-rw-${RUN_TOKEN}}"
export APP_RO_PASSWORD="${APP_RO_PASSWORD:-e2e-ro-${RUN_TOKEN}}"
export TRANSFERS_WORKER_PASSWORD="${TRANSFERS_WORKER_PASSWORD:-e2e-tw-${RUN_TOKEN}}"
export LEDGER_WORKER_PASSWORD="${LEDGER_WORKER_PASSWORD:-e2e-lw-${RUN_TOKEN}}"
export PAYMENT_WEBHOOK_SECRET="${PAYMENT_WEBHOOK_SECRET:-e2e-wh-${RUN_TOKEN}}"
export ENCRYPTION_KEK_ID="${ENCRYPTION_KEK_ID:-e2e-kek-v1}"
export ENCRYPTION_KEK_BASE64="$(head -c 32 /dev/urandom | base64 -w0)"
export LOG_LEVEL="${LOG_LEVEL:-info}"

export E2E_CANARY_ACCT="CANARY-ACCT-${RUN_TOKEN}"
export E2E_CANARY_ROUTE="CANARY-ROUTE-${RUN_TOKEN}"
export E2E_CANARY_HV_ACCT="CANARY-HV-ACCT-${RUN_TOKEN}"
export E2E_CANARY_HV_ROUTE="CANARY-HV-ROUTE-${RUN_TOKEN}"
export E2E_DLQ_CANARY="CANARY-DLQ-${RUN_TOKEN}"

TMPDIR_E2E="$(mktemp -d)"
cleanup() {
  docker compose "${COMPOSE_ARGS[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  rm -rf "${TMPDIR_E2E}"
  rm -f "${REPO_ROOT}/venom"*.log
}
trap cleanup EXIT

# Generate ephemeral Ed25519 keypair + real signed JWTs using Go stdlib (no backdoors).
cat > "${TMPDIR_E2E}/mint_auth.go" <<'GOEOF'
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"time"
)

func b64u(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func mint(priv ed25519.PrivateKey, sub string, roles []string) string {
	hdr, _ := json.Marshal(map[string]string{"alg": "EdDSA", "typ": "JWT"})
	claims, _ := json.Marshal(map[string]any{
		"sub":   sub,
		"roles": roles,
		"iat":   time.Now().Unix(),
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	signing := b64u(hdr) + "." + b64u(claims)
	sig := ed25519.Sign(priv, []byte(signing))
	return signing + "." + b64u(sig)
}

func main() {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		panic(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	pemOneLine := strings.ReplaceAll(strings.TrimSpace(string(pemBytes)), "\n", `\n`)

	out, _ := json.Marshal(map[string]string{
		"pub_pem":              pemOneLine,
		"operator_token":       mint(priv, "e2e-operator", []string{"treasury_operator"}),
		"approver_token":       mint(priv, "e2e-approver", []string{"treasury_approver"}),
		"self_approver_token":  mint(priv, "e2e-self-dual", []string{"treasury_operator", "treasury_approver"}),
		"finance_viewer_token": mint(priv, "e2e-finance-viewer", []string{"finance_viewer"}),
		"viewer_token":         mint(priv, "e2e-viewer", []string{"treasury_viewer"}),
		"compliance_token":     mint(priv, "e2e-compliance", []string{"compliance_officer"}),
	})
	fmt.Println(string(out))
}
GOEOF

AUTH_JSON="$(go run "${TMPDIR_E2E}/mint_auth.go")"
export AUTH_JWT_PUBLIC_KEY_PEM="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["pub_pem"])')"
OPERATOR_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["operator_token"])')"
APPROVER_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["approver_token"])')"
SELF_APPROVER_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["self_approver_token"])')"
FINANCE_VIEWER_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["finance_viewer_token"])')"
VIEWER_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["viewer_token"])')"
COMPLIANCE_TOKEN="$(printf '%s' "$AUTH_JSON" | python3 -c 'import sys,json; print(json.load(sys.stdin)["compliance_token"])')"

# Small raw NATS publisher script using existing services/backend nats.go dependency.
cat > "${TMPDIR_E2E}/natspub.go" <<'GOEOF'
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/nats-io/nats.go"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: natspub <url> <subject> <payload>")
		os.Exit(2)
	}
	nc, err := nats.Connect(os.Args[1], nats.Timeout(5*time.Second))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if _, err := js.Publish(os.Args[2], []byte(os.Args[3])); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
GOEOF

export E2E_API_URL="http://127.0.0.1:${E2E_API_PORT}"
export E2E_NATS_MONITOR_URL="http://127.0.0.1:${E2E_NATS_MONITOR_PORT}"
export E2E_NATS_URL="nats://127.0.0.1:${E2E_NATS_PORT}"
export E2E_DB_ADMIN_DSN="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB}?sslmode=disable"
export E2E_DB_RW_DSN="postgres://app_rw:${APP_RW_PASSWORD}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB}?sslmode=disable"
export E2E_DB_RO_DSN="postgres://app_ro:${APP_RO_PASSWORD}@127.0.0.1:${E2E_DB_PORT}/${POSTGRES_DB}?sslmode=disable"

docker compose "${COMPOSE_ARGS[@]}" up --build --wait

# Confirm runtime api & worker containers hold NO app_migrator credentials.
if docker compose "${COMPOSE_ARGS[@]}" exec -T api env | grep -q 'APP_MIGRATOR'; then
  echo "FAIL: api container must not receive APP_MIGRATOR credentials" >&2
  exit 1
fi
if docker compose "${COMPOSE_ARGS[@]}" exec -T worker env | grep -q 'APP_MIGRATOR'; then
  echo "FAIL: worker container must not receive APP_MIGRATOR credentials" >&2
  exit 1
fi

venom run testing/e2e/venom/*.yml \
  --var "base_url=${E2E_API_URL}" \
  --var "nats_monitor_url=${E2E_NATS_MONITOR_URL}" \
  --var "nats_url=${E2E_NATS_URL}" \
  --var "db_admin_dsn=${E2E_DB_ADMIN_DSN}" \
  --var "db_rw_dsn=${E2E_DB_RW_DSN}" \
  --var "db_ro_dsn=${E2E_DB_RO_DSN}" \
  --var "compose_project=${PROJECT}" \
  --var "operator_token=${OPERATOR_TOKEN}" \
  --var "approver_token=${APPROVER_TOKEN}" \
  --var "self_approver_token=${SELF_APPROVER_TOKEN}" \
  --var "finance_viewer_token=${FINANCE_VIEWER_TOKEN}" \
  --var "viewer_token=${VIEWER_TOKEN}" \
  --var "compliance_token=${COMPLIANCE_TOKEN}" \
  --var "webhook_secret=${PAYMENT_WEBHOOK_SECRET}" \
  --var "canary_acct=${E2E_CANARY_ACCT}" \
  --var "canary_route=${E2E_CANARY_ROUTE}" \
  --var "canary_hv_acct=${E2E_CANARY_HV_ACCT}" \
  --var "canary_hv_route=${E2E_CANARY_HV_ROUTE}" \
  --var "canary_dlq=${E2E_DLQ_CANARY}" \
  --var "natspub_src=${TMPDIR_E2E}/natspub.go" \
  --var "repo_root=${REPO_ROOT}"
