# Infrastructure & Runtime Profile

## Persistence & Schema Isolation

- **Persistence style:** State-Based PostgreSQL CQRS (`eventsalsa.dev/cqrs/persistence` + `pgx/v5`) across all five bounded contexts; no event store is used.
- **Schemas:** Distinct PostgreSQL schema per bounded context (`patrons`, `catalog`, `lending`, `fines`, `audit`), plus `infrastructure` for encryption keys, tombstones, Watermill SQL outbox tables, and durable poison/DLQ records.
- **Connection pool & query mode:** `pgxpool` with `MaxConns = 15`, `idle_in_transaction_session_timeout = 10s`, and `pgx.QueryExecModeExec` (PgBouncer transaction-pooling compatible).
- **Migrations:** Global `services/backend/migrations/` managed by `goose`.

## Transactional Messaging & Broker

- **Outbox:** Unpartitioned `infrastructure.outbox_messages` (`BYTEA` payload) and `infrastructure.outbox_offsets` managed by `watermill-sql/v4` (`InitializeSchema: false`, `AutoInitializeSchema: false`). Metadata JSON arguments are adapted to `text` for `pgx.QueryExecModeExec` compatibility.
- **Partitioning & retention:** Unpartitioned for v1. Partitioning by `created_at` with lag-aware retention can be enabled later if message volume warrants it.
- **Broker:** NATS JetStream (`nats:2.11-alpine`) using stream `LIBRARY_EVENTS` for published `*.integration.*` contracts (`patrons.integration.>`, `lending.integration.>`, `fines.integration.>`; durable consumers per subscribing bounded context).
- **Poison / DLQ sink:** Durable `infrastructure.poison_messages` table (`BYTEA` raw payload + metadata JSON) written by `middleware.PoisonQueueWithFilter` scoped per subscriber handler (never wrapped globally around `forwarder.Forwarder`).
- **Topology:**
  - `cmd/server` — REST HTTP API (OpenAPI + `ogen`), querying and dispatching commands against PostgreSQL.
  - `cmd/worker` — Watermill SQL outbox `forwarder.Forwarder` and NATS JetStream subscriber `Router`s for `catalog`, `fines`, `audit`, and `patrons`.

## Staff Authentication & Roles

- **Bearer tokens (fail-closed, constant-time compare):**
  - `API_AUTH_TOKEN` — authenticates role `librarian` (`Librarian` actor): routine patron, catalog, lending, fine payment, and read endpoints.
  - `MANAGER_AUTH_TOKEN` — authenticates role `manager` (`Manager` actor): authorized for `POST /patrons/{id}/suspension/lift` as well as all librarian/read operations.
- **Authorization boundary:** `GET /healthz` remains public. Missing or invalid tokens return `401 Unauthorized`; valid `librarian` tokens calling manager-only `POST /patrons/{id}/suspension/lift` return `403 Forbidden`.

## Encryption & Blind Indexes

- **KEK provider:** `kek/local` loaded from `ENCRYPTION_MASTER_KEY` (base64-encoded 32-byte key; dev/E2E default supplied in `infra/compose.yaml`).
- **DEK store:** `encryption/postgres` tables `infrastructure.encryption_keys` and `infrastructure.encryption_keys_tombstones`.
- **DEK scope:** `patron_contact` scoped by opaque `patron_id` UUID (`@encrypt(erasable)`).
- **KEK cache:** `kek.CachingKeyring` with `TTL = 30s`, invalidated strictly post-commit on `ErasePatron`.
- **Blind index:** `patrons.patrons.email_bidx` (nullable `UNIQUE`), computed via HMAC-SHA256 using dedicated `BLIND_INDEX_HMAC_KEY` over canonicalized (`strings.TrimSpace` + `strings.ToLower`) email. Written as SQL `NULL` on erasure.
- **Log & broker safety:** Request/error logging never emits email, phone, address, or raw request bodies. Published contracts omit patron PII entirely.

## Local Development & Verification

- **Compose project:** `iter12-library-loans` (`infra/compose.yaml`).
- **Host ports (`18600-18649`):** PostgreSQL `18600`, HTTP API `18601`, NATS client `18602`, NATS monitoring `18603`.
- **Venom E2E:** `testing/e2e/api/*.yml` executed against the running Compose stack with live PostgreSQL and NATS JetStream.
