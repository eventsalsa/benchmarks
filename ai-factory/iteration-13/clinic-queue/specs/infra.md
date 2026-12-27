# Clinic Queue — Infrastructure & Runtime Architecture

Operational overrides and runtime interpretations for `reception` and `consultations` (single source of truth; linked from `AGENTS.md`).

## 1. Persistence & Schema Isolation

- **Persistence style:** Event-Sourced for both `reception` and `consultations` (`eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, `eventsalsa.dev/cqrs/persistence/postgres`, `eventmap-gen -custom`).
- **PostgreSQL:** `postgres:17-alpine`, per-BC schemas (`reception`, `consultations`) owned by `app_migrator` via per-BC `goose` migrations under `services/backend/internal/component/<ctx>/infra/migrations/`.
- **Roles & pooling:** `app_rw` and `app_ro` (`LOGIN NOINHERIT`) wrapped with transaction-scoped `SET LOCAL ROLE <bc>_rw|<bc>_ro` (`RoleScopedPool`). Dedicated `reception_worker` and `consultations_worker` (`LOGIN INHERIT` -> `<bc>_rw`) pools for `consumer.Daemon` using `LeaderStrategyLease` and `DispatcherStrategyPoll` (PgBouncer transaction-pooling safe).
- **Colocated tables per schema:** `events`, `stream_heads`, `snapshots`, `consumer_instances`, `consumer_assignments`, `consumer_checkpoints`, `consumer_leader_leases`, `encryption_keys`, `encryption_keys_tombstones`, `dlq_entries`, `dlq_archive`, and inline read-model tables.
- **Same-transaction lookup constraints:** `reception` maintains inline read/lookup tables for active patient existence and unique email blind index (`email_bidx`, partial `UNIQUE WHERE email_bidx IS NOT NULL`) inside the `reception` schema so write invariants never depend on `query.Bus` or async read models.
- **Backward compatibility (Release 1 → Release 2):**
  - Migrations `001`–`007` are immutable; Release 2 adds additive nullable/defaulted columns in new `goose` migrations (`008_*`) under each BC schema (`reception.queue_board`: `referral_requested BOOLEAN NOT NULL DEFAULT FALSE`, `referral_specialty TEXT`; `consultations.consultation_summaries`: `triage_priority TEXT`, `referral_specialty TEXT`, `referral_notes_ct BYTEA`).
  - Committed `v1` domain events remain immutable (`frozen`). Side-by-side `v2` events use `eventmap-gen -upcast -custom` upcasters (`QueueEntryCalled v1->v2` leaves `priority` unset; `QueueEntryCompleted v1->v2` sets `referral_requested=false` and `referral_specialty` unset; `ConsultationOpened v1->v2` leaves `triage_priority` unset; `ConsultationCompleted v1->v2` leaves `referral_specialty` and `referral_notes` unset).
  - Snapshot decoders accept both Release 1 (`SchemaVersion: 1`) and Release 2 (`SchemaVersion: 2`) snapshots seamlessly without failing.
  - Both contexts keep backward-compatible `.v1` inbound JetStream subscriptions alongside `.v2` during rollout (dedicated durable consumer groups per version).

- **Connection TLS:** `sslmode=disable` is permitted strictly on isolated local/E2E Compose bridge networks; production requires `sslmode=verify-full`.

## 2. Messaging & Broker Routing

- **Broker:** NATS JetStream (`nats:2.11-alpine` locally/E2E; TLS `tls://` required in production) via Watermill (`watermill-nats/v2`).
- **Outbox relay:** Because both contexts are Event-Sourced, dedicated `consumer.Daemon` relays publish settled domain events directly from `<bc>.events` to versioned integration topics (no duplicate SQL outbox table). Each independent downstream consumer/policy uses its own durable JetStream consumer group.
- **Canonical envelope & AAD:** Stamp every broker message with canonical `eventsalsa.dev/cqrs/messaging` headers (`kind`, `scope`, `type`, `bc`, `content_type`, `trace_id`, `causation_id`, `event_id`, `encryption`). Recompute AAD strictly from logical identity (never physical topic, queue, or table names).
- **Integration topics:**
  - `reception.integration.patient_registered.v1`
  - `reception.integration.patient_erased.v1`
  - `reception.integration.queue_entry_called.v1` (backward-compatible inbound subscription retained during rollout)
  - `reception.integration.queue_entry_called.v2` (carries optional `priority`; published for all new calls)
  - `reception.integration.queue_entry_closed.v1`
  - `consultations.integration.consultation_completed.v1` (backward-compatible inbound subscription retained during rollout)
  - `consultations.integration.consultation_completed.v2` (carries `referral_requested` and optional non-PII `referral_specialty`; omits `referral_notes`; published for all new completions)
- **DLQ & poison handling:** Per-BC `dlq_entries` and `dlq_archive` (unpartitioned in Release 1; upgrade to `native`/`partman` range partitioning when archive volume warrants). Consumer middleware order (outermost-first): `DLQ Poison Sink -> Bounded Retry -> Recoverer -> Decrypt -> Handler`. Retry transient infrastructure errors only (max 3 retries, exponential backoff); route malformed, headerless, permanent decode/crypto, and exhausted messages as raw bytes (preserving ciphertext) into `<bc>.dlq_entries`. Invoke `ScrubBySubject(patient_id)` in both contexts during GDPR erasure. Wire `cmd/dlq` with a real NATS JetStream `dlq.Redriver`.
- **Worker supervision:** Unified `cmd/server` supervises HTTP server, both BC `consumer.Daemon` relays, and JetStream routers under `errgroup.WithContext` with graceful shutdown and readiness gating.

## 3. Encryption, KMS & Blind Indexes

- **KEK provider:** Scoped rotatable KEK pool behind `eventsalsa.dev/encryption/kek` loaded from environment variables (`KEK_RING_JSON`, `KEK_CURRENT_ID`) with historical KEKs kept mounted for rotation; fail fast on missing/invalid keys at startup. Production swaps the env-backed provider for a managed KMS provider via `bootstrap`.
- **At-rest crypto-shredding (`erasable`):**
  - Per-BC keystores (`reception.encryption_keys` + `reception.encryption_keys_tombstones`, `consultations.encryption_keys` + `consultations.encryption_keys_tombstones`).
  - Create subject DEKs (`CreateKey`) exclusively on primary subject creation (`PatientRegistered` in `reception`; `PatientProfileRecorded` in `consultations`). Load keys strictly via `GetActiveKey` on subsequent writes/encodes (never fall back to `CreateKey` on `ErrKeyNotFound`). Use `IsDestroyed` to distinguish erased subjects from missing keys.
  - Use stack-scoped `SessionCache` wrapping `env.OpenSession` with `defer session.Close()`.
  - `CachingKeyring` TTL is `5s` (bounded well inside the `60s` cross-replica erasure SLA); invoke `Invalidate()` strictly post-commit.
  - On erasure, run `DestroyKeys`, `snapshot.Store.Delete` (all snapshots for that patient's streams), live projection/blind-index scrubbing (`NULL`), and `dlq.ScrubBySubject` inside the same write transaction. Serialize concurrent writes against erasure via row locking on the patient record inside the write transaction.
- **Snapshots:** Order transformers `[Gzip, encrypt]` (compress plaintext before encrypting) with per-field wire DTOs for mixed PII/non-PII aggregates (`Patient`, `PatientRecord`, `Consultation`).
- **Blind indexes:** `HMACHasher` keyed by dedicated `BLIND_INDEX_HMAC_KEY` env secret (distinct from DEKs/KEKs). Canonicalize emails (`strings.ToLower(strings.TrimSpace(email))`), store SQL `NULL` on empty/erased values, enforce uniqueness with partial unique index `WHERE email_bidx IS NOT NULL`.
- **In-transit sealing:** `reception.integration.patient_registered.v1` carries `full_name` and `date_of_birth` inside a stateless Protobuf `SealedPayload` sub-message (`algorithm`, `kek_id`, `wrapped_dek`, `ciphertext`) sealed with `envelope.Seal` and AAD bound to canonical logical identity (message ID, type, originating BC). Outer broker header uses `MetaEncryption: none`. Cross-check routing headers against decoded contract before opening; fail closed on mismatch, missing metadata, or disallowed algorithm.
- **Kiosk credentials:** Generate cryptographically random opaque secrets (`crypto/rand`), return plaintext once on issuance, and store/emit only an HMAC-SHA256 verifier hash keyed by dedicated `KIOSK_CREDENTIAL_PEPPER` (compared in constant time via `hmac.Equal`). Never persist or log plaintext kiosk secrets.

## 4. API Edge, Contracts & Auth

- **Public contracts:** All-Protobuf under `contracts/protos/{reception,consultations}/{commands,queries,events}/v1/` generated via `buf` into `internal/component/<ctx>/public/{commands,queries,events}/v1/`. REST edge defined contract-first in `contracts/openapi/clinic-queue/v1/openapi.yaml` and generated via `ogen` into `internal/delivery/openapi/`.
- **Authentication & RBAC:** Ed25519 JWT Bearer tokens verified fail-closed via `AUTH_PUBLIC_KEY_PEM`, `AUTH_ISSUER`, and `AUTH_AUDIENCE` (zero test bypass headers, flags, or dev backdoors). Explicit operation-to-role authorization table covering every generated `ogen` operation for roles `receptionist`, `kiosk`, `clinician`, and `privacy_officer`.
- **Error opacity:** Keep `401` (unauthenticated) and `403` (unauthorized) distinct; map all untrusted decode, validation, auth, and domain refusal failures to uniform, non-disclosing `4xx` responses (never leaking SQL states, stack traces, internal errors, or key IDs).
- **Logging:** Stdlib `log/slog` JSON. Never log request bodies, patient PII, clinical notes, kiosk secrets, JWTs, DSNs, or encryption keys.

## 5. Verification Gates

- **Unit & domain:** `gofmt -l .`, `go vet ./...`, `golangci-lint`, `go-arch-lint`, `gosec -exclude-generated ./...`, `govulncheck ./...`, `go test -race -count=1 ./...` (`spectest` 1:1 with `domain.md` rules).
- **Specs & contracts:** `choreo lint -strict`, `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`, `buf lint`, `go generate ./...` clean check.
- **Live PostgreSQL integration & choreography:** `make test-integration` with `CHOREO_TRACE_OUT`, `choreo verify`, and `choreo diff -base ./specs -head <trace>` (`+0 / -0 / ~0`).
- **Black-box E2E (Venom):** `make test-e2e` against isolated Compose stack (`iter13-clinic-queue-e2e`, ports `19110–19113`) signing real Ed25519 JWTs from an ephemeral test keypair, asserting:
  - real `401`/`403` opaque auth/RBAC enforcement,
  - full reception-to-consultation flow via bounded polling,
  - cross-context GDPR erasure preserving queue & consultation history integrity,
  - zero plaintext PII/note/secret canaries in PostgreSQL tables, snapshots, NATS broker payloads, DLQ tables, and container logs,
  - malformed broker message exhaustion and durable persistence in `<bc>.dlq_entries`.
