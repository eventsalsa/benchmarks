# Runtime & Infrastructure Overrides (`clinic-queue`)

This document pins non-default runtime, persistence, messaging, encryption, and operational parameters for `clinic-queue`.

## 1. Persistence & Schema Isolation

- **Persistence style:** Event-Sourced for both `reception` and `consultations` using `eventsalsa.dev/store` + `eventsalsa.dev/cqrs/postgres` (`InTx`/`InReadTx`), `eventsalsa.dev/snapshot`, `eventsalsa.dev/consumer`, and `eventmap-gen -custom`.
- **Distinct PostgreSQL schemas:**
  - `reception`: event store, snapshots, inline projections, consumer checkpoints, and outbox/relay tables owned by `reception`.
  - `consultations`: event store, snapshots, inline projections, consumer checkpoints, and outbox/relay tables owned by `consultations`.
  - `infrastructure`: `encryption_keys` and `encryption_keys_tombstones` tables owned by `eventsalsa.dev/encryption/postgres` (schema created via `CREATE SCHEMA IF NOT EXISTS infrastructure;` before applying encryption migrations).
- **Snapshot cadence:** Declared per aggregate in `.choreo` (`Patient`: 5, `ClinicQueue`: 20, `KioskCredential`: 5, `Consultation`: 5).
- **Pool sizing (local dev / default):** `pgxpool` min 2, max 10 connections per process; explicit read-only transactions (`InReadTx`) for all `query.Bus` reads.

## 2. Message Broker & Cross-Context Contracts

- **Broker:** NATS JetStream (`nats:2.14.2-alpine`, local Compose ports `18422` client / `18423` monitor).
- **Outbox & forwarder:** State-changing event relays publish versioned cross-context integration contracts via `consumer.Reactor` (tailing the owning context's event store) onto NATS JetStream subjects; internal command fan-out uses durable JetStream consumers with `consumer.Daemon` checkpoints.
- **Topics (published cross-BC integration contracts only):**
  - `reception.integration.patient_called.v1`
  - `reception.integration.patient_erased.v1`
- **Data minimization on contracts:** Published integration contracts contain only opaque identifiers (`patient_id`, `ticket_id`, `queue_date`), status codes, and timestamps — zero plaintext patient personal data crosses the broker.
- **Poison / DLQ handling:** Failed inbound broker messages route after bounded retries (3 attempts with exponential backoff) to a durable JetStream dead-letter stream (`eventsalsa.poison`), exempting cancellation/shutdown/timeout so restart redelivery works cleanly. Raw poison payloads are stored as `BYTEA` bytes.
- **Worker topology:** Unified single binary (`services/backend/cmd/server`) supervises HTTP server, event-store `consumer.Daemon` loops, and NATS JetStream subscribers together with graceful shutdown on `SIGINT`/`SIGTERM`. A fatal error in any worker loop cancels sibling loops and exits non-zero.

## 3. Envelope Encryption, Crypto-Shredding & Blind Indexes

- **Erasable DEK scope:** `scope = "patient_pii"`, `scope_id = <patient_id>` (opaque UUID, never email/phone/name).
- **KEK provider:**
  - Local dev & E2E: `kek/local` loaded from environment variable (`CLINIC_QUEUE_MASTER_KEY_BASE64`, 32-byte AES-256 key; never hardcoded in source or committed).
  - Production target: KMS-backed `kek.Keyring` (e.g., `kek/awskms` or `kek/gcpkms`) keeping historical KEKs mounted during rotation.
- **Keyring cache:** `kek.NewCachingKeyring` with TTL `30s` and max capacity `1024` entries. `Invalidate()` is called strictly post-commit after `DestroyKeys`.
- **Snapshot encryption:** `Patient` snapshots use `[gzip, encryptTransformer]` (compress plaintext, then encrypt with `patient_pii` DEK). `Consultation` snapshots use a custom `snapshot.Codec[T]` with per-field ciphertext (`patient_pii` DEK by `patient_id`) so non-PII consultation metadata stays readable after erasure. `ClinicQueue` and `KioskCredential` snapshots hold zero patient PII.
- **Blind indexes (`eventsalsa.dev/encryption/hash`):**
  - `reception.patient_profiles.email_bidx`: nullable `TEXT` with partial `UNIQUE` index `WHERE email_bidx IS NOT NULL`.
  - Keyed by dedicated HMAC secret from `CLINIC_QUEUE_BLIND_INDEX_KEY_BASE64` (distinct from KEKs/DEKs).
  - Canonicalization: `strings.TrimSpace` + `strings.ToLower`.
  - Empty/redacted/erased emails write SQL `NULL` (never `HMAC("")`).
  - On erasure, `email_bidx` is set to `NULL` atomically inside the same `pgx.Tx` as `DestroyKeys`.
- **Logging confidentiality:** `log/slog` JSON handler emits only opaque IDs (`patient_id`, `ticket_id`, `consultation_id`, `credential_id`), event/command names, HTTP status codes, and coarse error classifications — never patient names, emails, phones, clinical notes, outcomes, or kiosk tokens.
- **Transport security:** Production terminates TLS 1.3 at the ingress proxy/load balancer; local Compose binds loopback only (`127.0.0.1:18400`).

## 4. Local Dev & E2E Topology

- **Compose project:** `iter12-clinic-queue` (`infra/docker/compose.yaml`).
- **Ports (`18400-18449`):** HTTP API `18400`, PostgreSQL `18432`, NATS client `18422`, NATS monitor `18423`.
- **E2E verification:** Venom API suite under `testing/e2e/api/` runs against the live stack (PostgreSQL + NATS JetStream + `cmd/server`) with canary confidentiality checks verifying zero plaintext PII in database tables, broker messages, and logs.
