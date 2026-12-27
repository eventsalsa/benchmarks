# Infrastructure & Architecture Decisions (`library-loans`)

Single source of truth for runtime interpretation across `patrons`, `catalog`, `lending`, `billing`, and `audit`.

## 1. Persistence & Schema Isolation

- **Persistence style:** State-based PostgreSQL 17 (`postgres:17-alpine`) using `eventsalsa.dev/cqrs/persistence` + `pgx/v5` (no append-only event store; zero imports of `eventsalsa.dev/store` or `eventsalsa.dev/cqrs/persistence/postgres`).
- **Contract event schemas:** Emitted events referenced in `.choreo` still live under `internal/component/<ctx>/domain/events/v1/` so `eventsalsa check-events` verifies immutability and `.choreo` field parity (`EVENT001`–`EVENT005`).
- **Schema isolation (`schema-isolation`):** One PostgreSQL schema per bounded context (`patrons`, `catalog`, `lending`, `billing`, `audit`) owned by `app_migrator`.
  - Per-BC `goose` migrations under `services/backend/internal/component/<ctx>/infra/migrations/`.
  - `app_rw` / `app_ro` (`LOGIN NOINHERIT`) wrapped per BC with `SET LOCAL ROLE <bc>_rw` / `<bc>_ro`.
  - Dedicated worker login roles (`patrons_worker`, `catalog_worker`, `lending_worker`, `billing_worker`, `audit_worker`) inheriting strictly their own `<bc>_rw`.
  - Out-of-band role provisioning via `infra/local/postgres/roles.sql` and `init-roles.sh` (zero embedded passwords in SQL migrations).
- **Pooling:** `pgxpool` with `pgx.QueryExecModeExec` (PgBouncer transaction-pooling compatible) and `idle_in_transaction_session_timeout = '30s'`.
- **Database constraints:**
  - `patrons.patrons`: unique partial indexes on `membership_number` and `email_bidx` where `status <> 'erased'`.
  - `catalog.books`: unique `isbn`; `catalog.copies`: unique `barcode`, FK to `catalog.books(book_id)`.
  - `lending.loans`: partial unique index `UNIQUE (copy_id) WHERE status = 'active'`.
  - `billing.fines`: unique `loan_id` (idempotent late-fee assessment).
  - `audit.return_audit_entries`: unique `loan_id` (idempotent audit recording).

## 2. Transactional Messaging & Dead-Letter Queues

- **Broker:** NATS JetStream (`nats:2.11-alpine`) via Watermill (`watermill-nats/v2` + `watermill-sql/v4` + `forwarder`).
- **Transactional outbox:** Contexts publishing integration contracts (`patrons`, `catalog`, `lending`) write raw `BYTEA` Protobuf envelopes into `<bc>.outbox_messages` (with offsets in `<bc>.outbox_offsets`) inside the exact same `pgx.Tx` as the aggregate state mutation and inline projection update. Outbox tables remain unpartitioned in release 1.
- **Independent fan-out:** Each consuming bounded context uses its own durable JetStream consumer group and dedicated worker loop inside `cmd/worker` supervised with `errgroup.WithContext`.
  - `lending` subscribes to `patrons.integration.*` and `catalog.integration.*`.
  - `catalog` subscribes to `lending.integration.loan_checked_out.v1` and `lending.integration.loan_returned.v1`.
  - `billing` subscribes to `lending.integration.loan_returned.v1`.
  - `audit` subscribes to `lending.integration.loan_returned.v1`.
- **Envelope & causation:** Stamp canonical `eventsalsa.dev/cqrs/messaging` headers (`kind`, `scope`, `type`, `bc`, `content_type`, `causation_id`, `trace_id`, `encryption`). Compute AAD from logical message identity, never physical topic/table names.
- **Consumer middleware order (outermost-first):** `Durable DLQ Poison Sink -> Bounded Retry (3 retries, exponential backoff) -> Panic Recovery -> Handler`.
- **Outbox forwarders:** Never wrapped in consumer retry, decryption, or DLQ middleware.
- **DLQ (`eventsalsa.dev/dlq`):** Colocated `<bc>.dlq_entries` and `<bc>.dlq_archive` tables (unpartitioned in release 1; `dlq_archive` partitioning deferred). Propagate `Record`/`RecordBatch` errors so brokers Nack rather than dropping poisoned messages; exempt `context.Canceled`/`context.DeadlineExceeded`.
- **Operator CLI (`cmd/dlq`):** Wired via `bootstrap/` for `stats`, `list`, `redrive` (two-phase `Redrive` with Watermill publisher), `resolve`, `discard`, `scrub` (`ScrubBySubject`), and `purge`.
- **Poison probe:** Each consuming worker handles malformed/unrecoverable payloads strictly via retry exhaustion / `PermanentFailure` into `<bc>.dlq_entries` without crashing or skipping.

## 3. Envelope Encryption & Confidentiality (`patrons`)

- **Strategy:** Field-level AES-256-GCM envelope encryption via `eventsalsa.dev/encryption` directly in `patrons/infra/persistence` (no unused `eventmap-gen` files).
- **Sensitive fields (`@encrypt(erasable)`):** `email`, `phone`, `address` on `Patron`, scoped by `patron_id`.
- **Keystore tables:** Colocated `patrons.encryption_keys` and `patrons.encryption_keys_tombstones` generated via `eventsalsa.dev/encryption` migrations.
- **KEK provider:** Environment/config-backed symmetric KEK ring (`KEK_RING_JSON` / `KEK_CURRENT_ID` loaded and validated fail-fast in `internal/config` with redacted logging; local/E2E defaults injected exclusively via Compose environment). No hardcoded production keys.
- **Cache:** Process-local `CachingKeyring` with short TTL (`30s`), invalidated strictly post-commit on `ErasePatron`.
- **Blind index (`eventsalsa.dev/encryption/hash`):** `email_bidx` computed via `HMACHasher` over normalized lowercase trimmed `email` using a dedicated `BLIND_INDEX_SECRET` distinct from KEKs/DEKs. Nullable column; stored as SQL `NULL` on empty or erased records.
- **Erasure:** `ErasePatron` atomically destroys the subject DEK (`DestroyKeys` with permanent tombstone), nulls `email_enc`, `phone_enc`, `address_enc`, `email_bidx`, commits `status = 'erased'`, writes `patrons.integration.patron_erased.v1` to outbox, and invokes `dlq.ScrubBySubject` across `patrons.dlq_entries` and `patrons.dlq_archive`.
- **Cross-context & wire secrecy:** Zero patron contact PII in `patrons.integration.*` contracts, `catalog`, `lending`, `billing`, `audit`, broker topics, or structured logs. Runtime canary checks in both integration and E2E suites assert zero plaintext canary occurrences across all DB tables, broker streams, and container logs.

## 4. Contracts, Edge Transport, Auth & RBAC

- **Public contracts (`contracts/protos/`):** All public commands, queries, and integration events defined in `.proto` (`v1`) and generated via `go tool buf generate ../../contracts/protos` into `services/backend/internal/component/<ctx>/public/{commands,queries,events}/v1/`.
- **REST API (`contracts/openapi/library-loans/v1/openapi.yaml`):** Contract-first OpenAPI 3.1 + `go tool ogen` generating into `services/backend/internal/delivery/oas/`. Hand-written resource handlers under `internal/delivery/` delegate strictly to `command.Bus` and `query.Execute`.
- **Health probes:** Unauthenticated `GET /healthz` (liveness) and `GET /readyz` (PostgreSQL + NATS readiness) for Compose and orchestration.
- **Authentication:** HS256 JWT Bearer verification (`AUTH_JWT_SECRET` loaded fail-fast in `internal/config`, issuer/audience validation, clock-skew tolerance `30s`) with zero test bypass headers, query params, or flags. Claims: `sub` (caller/patron UUID), `roles` (`librarian`, `patron`, `auditor`).
- **Authorization matrix (fail-closed, verified against full `ogen` operations list):**
  - `librarian`: full access to all patron, catalog, checkout/return, fine, and audit operations.
  - `auditor`: read-only access to loans, fines, catalog, and audit records (`403` on writes and patron contact PII).
  - `patron`: read-only access to own patron profile (`sub == patron_id`), own loans, own fines, and catalog (`403` on other patrons' data, audit logs, and all writes).
  - Unauthenticated -> opaque `401`; unauthorized -> opaque `403`; business refusals (`command.IsRejected`) and invalid inputs -> uniform opaque `400`/`404`/`409`/`422` without leaking SQL/internal/stack details.

## 5. Runtime, Entrypoints & Deferred Items

- **DI & logging:** Uber `fx` (`internal/bootstrap/`) keeping seams decoratable for `eventsalsa-choreo-trace`; stdlib `log/slog` JSON handler with PII/secret redaction.
- **Binaries:** `cmd/api` (HTTP server + graceful shutdown), `cmd/worker` (per-BC outbox forwarders + JetStream consumers + graceful shutdown), `cmd/dlq` (operator DLQ CLI), `cmd/migrate` (per-BC `goose` migration runner executed as `app_migrator`).
- **Local / E2E Compose:** `infra/local/compose.yaml` (`iter13-library-loans`, ports `19300-19303`) and `infra/e2e/compose.override.yaml` (`iter13-library-loans-e2e`, ports `19310-19313`, ephemeral `tmpfs`, dedicated `migrate` one-shot container running per-BC `goose` migrations as `app_migrator`, healthchecks on `/readyz`).
- **Deferred in release 1:** Client UI (`clients/`), OpenTelemetry exporters, MCP server exposure, `dlq_archive` range partitioning, container registry publishing pipelines.
