# Infrastructure Profile

## Persistence & CQRS

- **Style:** State-based PostgreSQL CQRS (`eventsalsa.dev/cqrs/persistence` + `pgx/v5`) with no append-only event store.
- **Database:** PostgreSQL 16 (containerized for local/Venom E2E and `testcontainers-go/modules/postgres` for `//go:build integration` tests).
- **Pool & query mode:** `*pgxpool.Pool` configured with `pgx.QueryExecModeExec`, `MaxConns: 20` (default runtime) / `MaxConns: 10` (worker), and `idle_in_transaction_session_timeout = '30s'`.
- **Single-active-loan constraint:** Partial unique index `UNIQUE (copy_id) WHERE status = 'active'` on `loans`, checked inside the `OpenLoan` write transaction.
- **Transactional outbox:** Unpartitioned `watermill-sql/v4` `outbox_messages` (`payload BYTEA`, `metadata JSON`) and `outbox_offsets` tables with `InitializeSchema: false` / `AutoInitializeSchema: false` (SQL migrations own schema) and a `QueryExecModeExec` schema adapter converting `[]byte` metadata to `text`. Partitioning and retention are intentionally deferred (unpartitioned default for initial volume).

## Encryption & Blind Indexes

- **Envelope encryption:** `eventsalsa.dev/encryption` with `eventsalsa.dev/encryption/postgres` (`infrastructure.encryption_keys` and `infrastructure.encryption_keys_tombstones`).
- **KEK provider:** `kek/local` loaded from base64-encoded 32-byte env var `LENDING_KEK_BASE64` (with `LENDING_KEK_ID`, default `local-v1`), wrapped in `kek.NewCachingKeyring` (`TTL: 5m`, `MaxEntries: 1024`). Post-commit `cachingKeyring.Invalidate()` runs immediately after `ErasePatron` commits.
- **DEK scope:** `patron_contact` keyed by opaque `patron_id` (erasable, non-rotatable).
- **Blind index:** Nullable unique `email_bidx BYTEA` column on `patrons`, computed via `hash.NewHMACHasher` using dedicated secret env var `LENDING_EMAIL_HMAC_SECRET`. Written as SQL `NULL` on erasure.

## Messaging & Broker

- **Real message broker:** NATS JetStream (`nats:2.10-alpine` with `-js`) via Watermill (`github.com/ThreeDotsLabs/watermill-nats/v2`).
- **Outbox forwarder:** Dedicated `forwarder.NewForwarder` running on its own Watermill `Router` (isolated from subscriber retry/poison middleware) with consumer group `lending.outbox_forwarder`, forwarding rows from `outbox_messages` to NATS JetStream topics.
- **Topics:**
  - `lending.events.loan_opened.v1` (internal)
  - `lending.events.loan_returned.v1` (internal)
  - `lending.events.late_fee_assessed.v1` (internal)
  - `lending.integration.loan_returned.v1` (published contract)
  - `lending.poison` (durable poison queue / DLQ stream)
- **Subscriber middleware order (per handler, outermost-first):** `PoisonQueueWithFilter` -> bounded `Retry` (exempting `context.Canceled`, `context.DeadlineExceeded`, `failure.IsPermanent`, and `command.IsRejected`) -> `Recoverer` -> handler.
- **Sensitive data minimization:** Internal events and `lending.integration.loan_returned.v1` carry only opaque IDs, timestamps, condition, overdue days, and late fee amount cents (no patron PII), so queued messages use `MetaEncryption: none` with canonical `eventsalsa_kind`, `eventsalsa_scope`, `eventsalsa_type`, `eventsalsa_bc`, `eventsalsa_content_type`, `eventsalsa_trace_id`, `eventsalsa_causation_id`, and `eventsalsa_event_id` metadata.

## HTTP REST API & Edge Auth

- **Contract & codegen:** Contract-first OpenAPI 3.0.3 (`api/openapi.yaml`) with `ogen` generated server under `internal/delivery/http/ogen/` anchored via `//go:generate`.
- **Authentication & authorization:** Fail-closed bearer-token `SecurityHandler` validating against configured API token env var `LENDING_API_TOKEN` with explicit per-operation role check (`librarian`). Authentication failures return `401`; authorization failures return `403`. Health endpoints (`/healthz`, `/readyz`) are unauthenticated.
- **Error mapping:** Uniform non-disclosing JSON error bodies mapping `command.IsRejected` sentinels to `400`/`404`/`409`/`410` and infrastructure errors to `500`.

## Deployment Topology & Entrypoints

- **Migrations:** `cmd/migrate` applies embedded idempotent SQL migrations (`001`–`005`) under a PostgreSQL advisory lock.
- **API server:** `cmd/server` serves HTTP REST API via `ogen` over `command.Bus` and `query.Bus`, with graceful shutdown.
- **Worker:** `cmd/worker` runs the Watermill SQL outbox `forwarder.Forwarder` (isolated router) and NATS JetStream policy/contract subscribers, with graceful shutdown.
- **Containerized E2E stack:** `docker-compose.yml` running `postgres`, `nats`, `migrate`, `api` (`cmd/server`), and `worker` (`cmd/worker`), verified end-to-end with a Venom test suite (`e2e/venom/`).
