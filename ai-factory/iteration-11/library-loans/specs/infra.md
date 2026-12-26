# Infrastructure & Operational Profile (`library-loans`)

Single source of truth for runtime, persistence, messaging, encryption, and deployment choices across all bounded contexts.

## 1. Persistence & Schema Isolation

1. **Style:** State-Based PostgreSQL CQRS (`eventsalsa.dev/cqrs/persistence` + `pgx/v5`) across all five bounded contexts (`patrons`, `catalog`, `loans`, `fines`, `audit`), with zero `eventsalsa.dev/store` event-store dependency.
2. **PostgreSQL schemas:** Distinct schema per bounded context, plus a shared `infrastructure` schema for encryption key metadata and Watermill SQL outbox tables:
   - `patrons` (`patrons`, `patron_directory`)
   - `catalog` (`books`, `copies`, `catalog_inventory`)
   - `loans` (`loans`, `patron_refs`, `copy_refs`, `patron_loans`)
   - `fines` (`fines`, `patron_fines`)
   - `audit` (`audit_records`, `audit_log`)
   - `infrastructure` (`encryption_keys`, `encryption_keys_tombstones`, `outbox_messages`, `outbox_offsets`)
3. **Migrations:** Global `services/backend/migrations/` executed via `goose` (pinned in `services/backend/go.mod`). Each migration creates its target schema explicitly (`CREATE SCHEMA IF NOT EXISTS ...`).
4. **Connection pooling & PgBouncer compatibility:** Use `pgx.QueryExecModeExec` (never `pgx.QueryExecModeCacheStatement`). Configure `*pgxpool.Pool` with `MaxConns: 20` (server), `MaxConns: 10` (worker), and `idle_in_transaction_session_timeout = '30s'`. Query handlers open explicit read-only transactions (`pgx.TxOptions{AccessMode: pgx.ReadOnly}`).

## 2. Transactional Messaging & Broker

1. **Broker:** NATS JetStream (`nats:2.11-alpine`), stream `LIBRARY_LOANS` capturing published integration contract subjects (`patrons.integration.>`, `catalog.integration.>`, `loans.integration.>`, `fines.integration.>`).
2. **Transactional SQL outbox:** State-Based writes persist aggregate state and insert Watermill `outbox_messages` (`BYTEA` payload) via `watermill-sql/v4` + `forwarder.NewPublisher` inside the same `pgx.Tx`. Both `InitializeSchema` and `AutoInitializeSchema` are `false`.
3. **Outbox partitioning & retention:** Default unpartitioned `infrastructure.outbox_messages` and `infrastructure.outbox_offsets` for release 1. Revisit daily range partitioning on `created_at` once sustained outbox volume justifies retention drops.
4. **Worker topology:** Dedicated `cmd/worker` process running the Watermill SQL `forwarder.Forwarder` (isolated on its own `Router`, consumer group `library_loans.outbox_forwarder`) and a separate consumer `Router` for cross-BC Inbound ACL subscribers, with per-handler middleware order `PoisonQueueWithFilter` -> bounded `Retry` -> `Recoverer` -> `Handler`.
5. **Poison / DLQ sink:** Durable NATS JetStream subject `library_loans.poison` storing raw `BYTEA` payloads with metadata headers (`eventsalsa_type`, `eventsalsa_bc`, `eventsalsa_event_id`) for inspection and replay.
6. **Causation propagation:** Stamps `eventsalsa_kind`, `eventsalsa_scope`, `eventsalsa_type`, `eventsalsa_bc`, `eventsalsa_content_type`, `eventsalsa_event_id`, `eventsalsa_causation_id`, and `eventsalsa_trace_id` on every message via `eventsalsa.dev/cqrs/messaging`.

## 3. Envelope Encryption, Crypto-Shredding & Blind Indexes

1. **KEK provider:** `eventsalsa.dev/encryption/kek/local` loaded from base64 environment variable `PATRON_KEK_BASE64` (with `PATRON_KEK_ID`, default `local-v1`), wrapped in `kek.NewCachingKeyring` (TTL `5m`, max entries `1000`). Historical KEKs remain mounted in the keyring during rotation. Production swaps the provider to AWS/GCP KMS in `bootstrap`.
2. **DEK storage:** `eventsalsa.dev/encryption/postgres` targeting `infrastructure.encryption_keys` and `infrastructure.encryption_keys_tombstones`, with `scope = "patron_contact"` and opaque `scope_id = patron_id`.
3. **Erasure lifecycle:**
   - `RegisterPatron` creates `key_version = 1` via `keyStore.CreateKey` inside the write `pgx.Tx`.
   - `UpdatePatronContact` fetches the active DEK via `keyStore.GetActiveKey` (never `CreateKey`), rejecting `ErrKeyNotFound` / `ErrKeyDestroyed`.
   - `ErasePatron` scrubs ciphertext columns to `NULL`, sets `email_bidx = NULL`, calls `keyStore.DestroyKeys` atomically inside the write `pgx.Tx`, and calls `cachingKeyring.Invalidate()` post-commit.
   - Reads redact `ErrKeyNotFound` on erasable contact fields to `""`.
4. **Blind index (`email_bidx`):** Exact-match uniqueness on canonicalized (`strings.TrimSpace` + `strings.ToLower`) patron email via `hash.NewHMACHasher` using a dedicated secret `PATRON_EMAIL_HMAC_SECRET_BASE64`. Stored in nullable `UNIQUE` column `patrons.patrons.email_bidx` (SQL `NULL` on erased or empty values, never `HMAC("")`).
5. **Broker & log hygiene:** Published integration contracts contain only opaque IDs and statuses — zero patron `email`, `phone`, or `address` fields enter `outbox_messages`, NATS JetStream, DLQs, or `log/slog` structured logs.

## 4. Deployment & Local Ports

1. **Processes:** `cmd/server` (REST HTTP API over `net/http` + `ogen`) and `cmd/worker` (Watermill forwarder + NATS JetStream consumer router).
2. **Local Compose stack (`infra/compose.yaml`, project `iter11-library-loans`):**
   - PostgreSQL 17: host `18300` -> container `5432`
   - NATS JetStream 2.11: host `18301` -> container `4222`, monitoring `18302` -> `8222`
   - Backend `server`: host `18310` -> container `8080`
   - Backend `worker`: internal only (connects to PostgreSQL + NATS)
