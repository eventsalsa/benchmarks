# Infrastructure & Runtime Profile

Overrides and pinned operational parameters for the clinic reception and consultation backend.

## Repository Layout

1. Monolith-first monorepo layout: `specs/`, `contracts/`, `services/backend/`, `infra/`, `testing/e2e/api/`.
2. Bounded contexts live under `services/backend/internal/component/{reception,consultation}/{domain,public,infra}/`.
3. Transport adapters live under `services/backend/internal/delivery/http/rest/` using OpenAPI + `ogen` codegen.
4. Composition root lives under `services/backend/internal/bootstrap/`.
5. Runnable entrypoints: unified `cmd/server` running HTTP REST server, `consumer.Daemon` instances, and Watermill broker `Router` with graceful shutdown.

## Persistence & Database Isolation

1. Both `reception` and `consultation` use **Event-Sourced** persistence with `eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, `eventsalsa.dev/cqrs/persistence/postgres`, and `eventsalsa.dev/consumer`.
2. Distinct PostgreSQL schemas per bounded context:
   - `reception`: `events`, `stream_heads`, `snapshots`, `consumer_*`, `encryption_keys`, `encryption_keys_tombstones`, `patient_directory`, `queue_board`, `kiosk_credentials`, `follow_ups`, `poison_messages`.
   - `consultation`: `events`, `stream_heads`, `snapshots`, `consumer_*`, `encryption_keys`, `encryption_keys_tombstones`, `consultation_records`, `poison_messages`.
3. Event tables default to unpartitioned (`PartitionStrategyNone`) for clinic queue volume.
4. SQL migrations are managed in `services/backend/migrations/` using `goose` embedded migrations and applied at startup or via explicit migration command.
5. Snapshots run every 5 events per aggregate stream with `[Gzip, encrypt]` or field-level encrypted `snapshot.Codec[T]`, deleted transactionally on erasure.
6. Pool sizing: `*pgxpool.Pool` uses `QueryExecModeExec` (PgBouncer transaction-pooling compatible) and `MaxConns >= NumDaemons * (1 + maxHandlers) + headroom` (default `20` in local/E2E stack).
7. Consumer leader strategy: `consumer.LeaderStrategyLease` with `consumer.DispatcherStrategyPoll`.
8. Poison handling: `consumer.Reactor` relays use `WithMaxRetries(5)` and a durable PostgreSQL poison table per context (`<bc>.poison_messages`).

## Message Broker & Cross-Context Integration

1. Real message broker: **NATS JetStream** (`nats:2.11-alpine`) via `github.com/ThreeDotsLabs/watermill-nats/v2`.
2. Outbound contracts are published by sequential `consumer.Reactor` relays tailing each context's event store (no SQL outbox needed for event-sourced contexts).
3. Published contract schemas are defined in Protobuf under `contracts/protos/<ctx>/v1/` generating Go stubs into `services/backend/internal/component/<ctx>/public/events/`.
4. Broker topics follow `<ctx>.integration.<event>.v1`:
   - `reception.integration.patient_called.v1`
   - `reception.integration.patient_erased.v1`
   - `consultation.integration.consultation_recorded.v1`
5. Watermill subscriber middleware order (outermost-first): `PoisonQueueWithFilter` (durable PostgreSQL poison table) -> bounded `Retry` -> `Recoverer` -> `Handler`.
6. Outer Watermill message metadata carries `MetaEncryption: none` for Proto contracts that embed field-level `SealedPayload`.

## Encryption & Key Management

1. At-rest encryption uses `eventsalsa.dev/encryption/postgres` with distinct per-BC `encryption_keys` and `encryption_keys_tombstones` tables.
2. KEK provider: `eventsalsa.dev/encryption/kek/local` (base64-encoded 256-bit keys supplied via environment variables, supporting historical KEKs during rotation; swappable to AWS/GCP KMS in `bootstrap`).
3. Key scopes:
   - `reception.patient` (erasable, keyed by `patient_id`).
   - `reception.kiosk_credential` (rotatable, keyed by `credential_id`).
   - `consultation.patient` (erasable, keyed by `patient_id`).
4. In-transit encryption for `reception.integration.patient_called.v1`: stateless `envelope.Seal` / `envelope.Open` with AES-256-GCM (`SealedPayload` proto sub-message) using a transit KEK (`transit-v1`) and AAD recomputed from `messaging.BuildAAD(eventID, contractType, producerBC)`.
5. `kek.CachingKeyring` TTL: `2s` (strictly below the 5s GDPR erasure SLA), invalidated post-commit after `DestroyKeys`.
6. Blind indexes: HMAC-SHA256 via `eventsalsa.dev/encryption/hash` keyed with a dedicated `CLINIC_HMAC_KEY` env var (distinct from KEKs) for `patient_directory.email_bidx` (canonicalized trimmed+lowercased) and `kiosk_credentials.token_bidx`. Both columns are nullable `UNIQUE` and set to SQL `NULL` on erasure or revocation.

## Edge Security & Verification

1. REST API uses Bearer token authentication validated in `ogen`'s `SecurityHandler` with fail-closed operation-to-role mapping:
   - `reception_staff` role: patient registration/reads, queue check-in/call/cancel/no-show/reads, kiosk credential issue/rotate/revoke/reads, follow-up schedule/cancel/reads.
   - `privacy_officer` role: `ErasePatient`.
   - `clinician` role: `RecordConsultation` and consultation reads.
   - `kiosk` role: `CheckInPatient` (authenticated via live non-revoked kiosk credential verified against `token_bidx`).
2. Error mapping collapses internal failures to uniform non-disclosing HTTP responses (`400`/`401`/`403`/`404`/`409`/`410`/`422`/`500`) using `*/public/errors.go` sentinels.
3. Live PostgreSQL integration tests run under `//go:build integration` in `services/backend/integration_test/` using `testcontainers-go/modules/postgres`.
4. Containerized E2E stack in `infra/docker-compose.yml` runs PostgreSQL 17, NATS JetStream, and the `clinic-backend` service, verified by a Venom E2E API test suite in `testing/e2e/api/`.
