# System Infrastructure Specification (`clinic-queue`)

Shared runtime and operational architecture defaults across all bounded contexts in `clinic-queue`.

## 1. Persistence & Schema Isolation

1. Both bounded contexts (`reception` and `consultations`) use **Event-Sourced** persistence backed by PostgreSQL 17 (`eventsalsa.dev/store` and `eventsalsa.dev/cqrs/persistence/postgres`).
2. Each bounded context owns a dedicated PostgreSQL schema:
   - `reception`: event store streams, snapshots, inline read models (`patients`, `queue_entries`, `kiosk_credentials`), and `reception` SQL outbox tables (`outbox_messages`, `outbox_offsets`).
   - `consultations`: event store streams, snapshots, inline read models (`consultations_summary`, `patient_consultation_index`), and `consultations` SQL outbox tables (`outbox_messages`, `outbox_offsets`).
   - `infrastructure`: shared `encryption_keys` and `encryption_keys_tombstones` tables owned by `eventsalsa.dev/encryption/postgres`.
3. Schema migrations live in global `services/backend/migrations/` executed via `goose`, creating schemas explicitly (`CREATE SCHEMA IF NOT EXISTS ...`) before creating tables.
4. `pgxpool` sizing defaults to `MaxConns = 16`, `MinConns = 2` for the unified `cmd/server` binary.

## 2. Messaging & Broker Routing

1. Cross-context integration contracts flow through transactional BYTEA SQL outboxes (`outbox_messages` / `outbox_offsets`) forwarded to **NATS JetStream** via Watermill (`github.com/ThreeDotsLabs/watermill-nats/v2`).
2. Each published contract maps to a dedicated JetStream subject matching its versioned topic constant:
   - `reception.integration.patient_called.v1`
   - `reception.integration.patient_erased.v1`
   - `consultations.integration.consultation_completed.v1`
3. Each bounded context consumes peer contracts using durable JetStream consumer groups and dead-letter subjects (`*.dlq`) ordered outside decrypt/dispatch middleware.
4. All Watermill messages carry canonical routing metadata (`eventsalsa_type`, `eventsalsa_bc`, `eventsalsa_event_id`, `eventsalsa_encryption`) and fail closed when metadata is missing or invalid.

## 3. Envelope Encryption, Crypto-Shredding & Blind Indexes

1. Sensitive patient fields annotated `@encrypt(erasable[, by: patient_id])` are encrypted with subject-scoped AES-256-GCM envelope encryption (`eventsalsa.dev/encryption` with `kek.CachingKeyring`, `TTL = 5m`, invalidated strictly **post-commit** on erasure).
2. Local development and containerized E2E use `kek/local` with an explicit KEK ID configured via environment variable (`CLINIC_KEK_KEY`, `CLINIC_KEK_ID`); production deploys swap the KEK wrapper to KMS without changing domain or codec logic.
3. Exact-match lookup on patient email uses a nullable `UNIQUE` blind index column (`reception.patients.email_bidx`) computed via `hash.NewHMACHasher` keyed by a dedicated HMAC secret (`CLINIC_HMAC_SECRET`), canonicalized with `strings.TrimSpace` + `strings.ToLower`. Empty or erased emails store SQL `NULL` (never `HMAC("")`).
4. Cross-context integration contracts (`patient_called.v1`, `patient_erased.v1`, `consultation_completed.v1`) are **PII-minimized** (carrying only opaque IDs, outcomes, rooms, and timestamps) so no plaintext patient personal data crosses the broker.
5. Intra-BC SQL outbox payloads use whole-payload envelope encryption bound to `messaging.BuildAAD(msg.UUID, msgType, bc)` when carrying sensitive fields; `eventsalsa_encryption` metadata is always set explicitly.
6. Application logs (`log/slog`) never emit plaintext patient name, email, phone, date of birth, visit reason, consultation notes, raw kiosk credential secrets, or cryptographic keys.

## 4. Edge Security & Delivery

1. REST endpoints are defined in OpenAPI under `contracts/openapi/clinic/v1/` and served via generated `ogen` handlers mounted by `cmd/server`.
2. Public API endpoints enforce role-based authentication at the delivery edge before dispatching to `command.Bus` or `query.Bus`:
   - Bearer API tokens configured via environment variables map cleanly to actors (`Receptionist`, `Clinician`, `DataProtectionOfficer`).
   - Kiosk endpoints accept issued kiosk credentials validated by `reception` and never expose staff operations.
3. Command buses mount middleware outermost-first: `ObservabilityMiddleware -> DisallowNestedCommandMiddleware -> ErrorClassifierMiddleware -> RetryMiddleware`. Query buses mount `ObservabilityMiddleware -> DisallowInCommandMiddleware`.
4. Untrusted ingress failures (decode, auth, missing/erased patient, invalid credential) map to uniform non-disclosing `4xx` responses (never `500`).

## 5. Verification Gates

1. `make verify` (`gofmt`, `go vet`, `go build`, `go test -race -count=1`, `go-arch-lint check`).
2. `choreo lint -strict ./specs`, `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`.
3. Live PostgreSQL integration suite (`make test-integration`, `-tags=integration`) with `CHOREO_TRACE_OUT` capture, `choreo verify`, and `choreo diff -base ./specs -head <trace>` at `+0 / -0 / ~0`.
4. Containerized Venom E2E API suite (`make e2e`) against the `iter11-clinic-queue` Compose stack (PostgreSQL 17 + NATS JetStream + `cmd/server`).
