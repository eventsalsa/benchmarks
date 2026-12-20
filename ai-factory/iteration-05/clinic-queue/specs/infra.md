# Clinic Queue Infrastructure Specification

Operational parameters and persistence overrides for the `services/backend` modular monolith.

## Persistence & Event Sourcing

1. Both `triage` and `consultation` bounded contexts use Event-Sourced persistence (`eventsalsa.dev/store/postgres` and `eventsalsa.dev/cqrs/persistence/postgres`) sharing one PostgreSQL 17 database in schema `public` with separate `stream_type` values (`triage_ticket`, `consultation`).
2. `triage_queue` and `consultations` projections run inline inside the command write `pgx.Tx` with `WHERE table.version < $N` idempotency guards.
3. No snapshots are configured for either aggregate; every stream stays short (2–4 events per visit).

## Encryption & Key Management

4. `triage` encrypts `PatientCheckedIn.contact_phone` using `eventsalsa.dev/encryption` envelope encryption (AES-256-GCM) backed by `eventsalsa.dev/encryption/postgres` (`encryption_keys` table in schema `public`), DEK scope `triage.patient_contact`, keyed by `patient_id`.
5. `bootstrap.Config` accepts an injected `kek.Wrapper` (defaulting to `eventsalsa.dev/encryption/kek/local` with key ID `clinic-kek-v1` when `LocalKEK` is supplied), wrapped by `kek.NewCachingKeyring` (TTL `5m`, max entries `1024`). Production deployments inject a cloud KMS wrapper via `bootstrap.Config` without modifying domain, persistence, or bootstrap code.
6. The `CheckInPatient` command transaction checks `triage_erased_patients` before appending `NoStream` events, rejecting erased patients with `ErrPatientContactErased`, and creates the `patient_id` DEK (`key_version = 1`) via `CreateKey` strictly when no key exists for a non-erased patient. The `FieldCodec.Encode` hook only calls `GetActiveKey` (never `CreateKey`), and `FieldCodec.Decode` maps `encryption.ErrKeyNotFound` to redacted `""` so historical streams remain replayable after erasure.
7. On `PatientContactErased`, the inline `triage_queue` projection calls `keyStore.DestroyKeys(ctx, tx, "triage.patient_contact", patientID)` and inserts a tombstone row into `triage_erased_patients` in the same write `pgx.Tx`, and the command handler calls `cachingKeyring.Invalidate()` strictly post-commit.
8. Non-PII projections and relays skip decrypting `contact_phone`; `PatientTriaged` carries zero PII so `triage.integration.patient_triaged.v1` contains no sensitive fields.

## Messaging & Async Consumers

9. Outbound integration contract `triage.integration.patient_triaged.v1` is published by a sequential `consumer.Reactor` relay in `triage/infra/reactors` (no SQL outbox, `WithStartFromHead()`, `WithMaxRetries(3)`, `WithPoisonHandler` recording exhausted failures) over Watermill `gochannel.GoChannel` (monolith in-process broker) using Protobuf binary payloads (`*pb.PatientTriagedV1`, timestamp validity guarded before marshal) and `event_id` / `trace_id` metadata headers.
10. `consultation/infra/messaging` mounts the Watermill `Router` with outermost-first middleware: `PoisonQueueWithFilter` (topic `clinic.dlq.v1`) -> `Retry` (max 3 retries, skipping `command.IsRejected(err)` and permanent decode errors) -> `Recoverer`.
11. `consumer.Daemon` uses `LeaderStrategyLease` and `DispatcherStrategyPoll` with `pgx.QueryExecModeExec` for PgBouncer transaction-pooling compatibility.

## Connection Pool Budgets

12. Shared `*pgxpool.Pool` sizing follows `MaxConns >= NumDaemons * (1 + max concurrent handlers) + Headroom`. With 1 `consumer.Daemon` (relay, max 2 concurrent handlers) plus HTTP handlers, service default is `MaxConns = 16` (`MinConns = 2`, `idle_in_transaction_session_timeout = 30s`). Integration tests allocate `MaxConns = 16`.

## Delivery & Auth

13. `services/backend/internal/delivery/http` serves REST JSON endpoints with strict JSON decoding (`DisallowUnknownFields`, single JSON value, non-empty body required for POST commands) and role-based header authentication (`X-Clinic-Role` in `Receptionist`, `Nurse`, `Physician` and `X-Clinic-Actor`) enforced before `command.Bus.Dispatch`; missing headers return `401`, unknown or unauthorized roles return `403`, and auth is never bypassed in production or tests.
