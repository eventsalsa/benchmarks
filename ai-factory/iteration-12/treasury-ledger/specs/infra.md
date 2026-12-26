# Infrastructure & Runtime Overrides

Single source of truth for runtime, persistence, messaging, encryption, and deployment choices in `treasury-ledger`.

## 1. Persistence & PostgreSQL Schemas

1. **Persistence style:** Both `transfers` and `ledger` use Event Sourcing (`eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, `eventsalsa.dev/cqrs/persistence/postgres`, `eventsalsa.dev/consumer`).
2. **Schema isolation:** Distinct PostgreSQL schemas in one database (`treasury_ledger`):
   - `transfers` — `events`, `stream_heads`, `snapshots`, `consumer_*`, `transfer_views`
   - `ledger` — `events`, `stream_heads`, `snapshots`, `consumer_*`, `account_balances`, `ledger_entries`
   - `infrastructure` — `encryption_keys`, `encryption_keys_tombstones`
3. **Partitioning:** `events` tables use default unpartitioned strategy (`PartitionStrategyNone`) for Release 1.
4. **Snapshots:**
   - `transfers.Transfer`: snapshot every `5` events (`SchemaVersion: 1`)
   - `ledger.Account`: snapshot every `10` events (`SchemaVersion: 1`)
   - `ledger.JournalEntry`: snapshot every `5` events (`SchemaVersion: 1`)
   - `BestEffortSnapshotSave: false` (fail loudly and roll back atomically on snapshot save error).
5. **Migrations:** Global SQL migrations under `services/backend/migrations/` executed via `goose`.

## 2. Pools & Consumer Daemons

1. **PgBouncer / pool settings:** `pgxpool` `MaxConns = 16` per process (covering daemon polling + concurrent handlers + HTTP queries), `idle_in_transaction_session_timeout = 30s`, `consumer.LeaderStrategyLease`, and `consumer.DispatcherStrategyPoll`.
2. **Consumer daemon isolation:** Run one `consumer.Daemon` per bounded-context store using schema-qualified tables (`transfers.consumer_*` and `ledger.consumer_*`).
3. **Relay & consumer failure policy:** Retry transient failures up to `5` times with exponential backoff; wrap deterministic/contract/decode failures with `failure.Permanent` and route exhausted or permanent failures to the durable poison subject `treasury.poison.v1` before advancing checkpoints.

## 3. Message Broker (NATS JetStream) & Topics

1. **Broker:** Real `nats:2-alpine` with JetStream enabled (`-js -m 8222`), stream `TREASURY_EVENTS` retaining subjects:
   - `transfers.integration.transfer_settled.v1`
   - `ledger.integration.notification_requested.v1`
   - `treasury.poison.v1`
2. **Outbox/Relay pattern:** Event-Sourced `consumer.Reactor` relays tail each bounded context's event store (`WithStartFromHead()`) and publish Protobuf-encoded versioned contracts onto NATS JetStream with Watermill metadata headers (`eventsalsa_kind`, `eventsalsa_scope`, `eventsalsa_type`, `eventsalsa_bc`, `eventsalsa_content_type`, `eventsalsa_event_id`, `eventsalsa_causation_id`, `eventsalsa_trace_id`, `eventsalsa_encryption`).
3. **Cross-BC delivery:** `ledger`'s `SettlementPolicy` subscribes via a durable JetStream pull consumer (`ledger-settlement-policy`) using Watermill router middleware ordered outermost-first: `PoisonQueueWithFilter` -> `Retry` -> `Recoverer` -> `Handler`.
4. **No plaintext PII on broker:** Neither `account_number` nor `routing_number` is ever included in integration contracts or broker payloads; outer Watermill messages carry `eventsalsa_encryption: none` because contracts contain only non-sensitive settlement/notification identifiers and amounts.

## 4. Envelope Encryption

1. **Algorithm & keyring:** `eventsalsa.dev/encryption/postgres` + `cipher/aesgcm` + `kek.NewCachingKeyring` (TTL `5m`, max `1024` entries).
2. **KEK source:** Local/env AES-256 KEK configured via `TREASURY_KEK_ID` and `TREASURY_KEK_BASE64` for local dev and containerized E2E (production swaps in a cloud KMS `kek.Keyring` implementation).
3. **Key scopes:**
   - `transfers_account_details` (keyed by `transfer_id`, rotatable)
   - `ledger_account_details` (keyed by `account_id`, rotatable)
4. **Snapshot protection:** Aggregate snapshots carrying encrypted banking details (`Transfer`, `Account`) apply `[gzip, encryptTransformer]` via `snapshot.FuncTransformer` using the aggregate's rotatable DEK on the explicit transaction.
5. **Log hygiene:** Structured `log/slog` JSON logs never emit `account_number`, `routing_number`, raw webhook secrets, bearer tokens, or decrypted DEKs.

## 5. Edge Security & REST API

1. **Operator API auth:** Bearer token authentication (`API_AUTH_TOKEN`) at the HTTP delivery edge before `command.Bus` / `query.Bus`; missing or invalid tokens return uniform `401 Unauthorized`.
2. **Webhook auth:** HMAC-SHA256 verification of `X-Signature` over `"<timestamp>.<raw_body>"` using `PAYMENT_WEBHOOK_SECRET` with `X-Timestamp` freshness window `5m`; invalid, expired, or missing signatures return uniform `401 Unauthorized`.
3. **REST endpoints (OpenAPI 3.0 + `ogen`):**
   - `GET /healthz` (unauthenticated liveness check)
   - `POST /v1/accounts` (open treasury account -> `201 Created`)
   - `GET /v1/accounts` and `GET /v1/accounts/{accountId}` (list/get account balances)
   - `GET /v1/accounts/{accountId}/entries` (list ledger entries for an account)
   - `GET /v1/entries` (list all ledger entries)
   - `POST /v1/transfers` (initiate transfer -> `201 Created`)
   - `GET /v1/transfers` and `GET /v1/transfers/{transferId}` (list/get transfers)
   - `POST /v1/webhooks/payment-provider` (signed settlement/failure callback -> `200 OK` / `401` / `409`)

## 6. Deployment Topology & Verification

1. **Process split:** `cmd/server` serves REST API and webhook ingress (port `8080`, host `18500`); `cmd/worker` runs `transfers` and `ledger` `consumer.Daemon`s, event-store relays, and Watermill NATS JetStream subscribers.
2. **Live verification:**
   - PostgreSQL integration tests (`make test-integration`) verify real schemas, OCC, snapshots, encryption canary checks (no plaintext banking details in DB/snapshots/logs), and idempotency.
   - Containerized E2E API verification (`make e2e`) runs Venom suites under `testing/e2e/api/` against `infra/compose.yaml` (`iter12-treasury-ledger`) with live `postgres:17-alpine`, `nats:2-alpine` JetStream, `server`, and `worker`.
