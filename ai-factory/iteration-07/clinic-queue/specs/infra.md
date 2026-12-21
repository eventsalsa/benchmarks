# Clinic Queue Infrastructure

## Persistence Profiles

- Both bounded contexts (`reception` and `consultation`) are Event-Sourced using `eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, and `eventsalsa.dev/cqrs/persistence/postgres`.
- PostgreSQL schemas: `reception` owns `events`, `stream_heads`, `snapshots`, `patient_directory`, `queue_board`, and `kiosk_tokens`; `consultation` owns `events`, `stream_heads`, `snapshots`, `consultation_summaries`, and `follow_up_schedule`; `infrastructure` owns `encryption_keys`, `encryption_keys_tombstones`, and consumer coordination tables (`consumer_instances`, `consumer_assignments`, `consumer_checkpoints`, `consumer_leader_leases`).
- Aggregate streams (`Consultation`, `FollowUp`, `Patient`, `QueueEntry`) snapshot every 5 events using `snapshot.EveryNEvents(5)`.
- Inline projections run synchronously inside the aggregate append transaction. `patient_directory` decrypts erasable patient fields and maintains a nullable unique `phone_bidx`; `queue_board`, `follow_up_schedule`, and non-PII wiring skip encrypted field decryption. `follow_up_schedule` stores `instructions_ciphertext` and guards idempotent upserts with `WHERE version < $N`; `GetFollowUp` decrypts instructions on read inside an explicit read transaction with a stack-scoped session cache and zero-redacts them when the patient key is missing or destroyed.
- `ErasePatient` and `RedactPatientConsultation` run in an explicit write transaction without post-delete snapshot re-save: they append the erasure event, apply inline projection side effects (including `DestroyKeys` and snapshot deletion), commit, then call `cachingKeyring.Invalidate()` strictly after commit.
- Integration suite uses one shared PostgreSQL test container (`testcontainers-go/modules/postgres`) with one shared `pgxpool.Pool` sized with headroom for concurrent commands, queries, consumer daemon polling, and Watermill handlers.

## Encryption and Key Management

- Local KEK provider: `encryption/kek/local` with KEK ID `kek/local`; `kek.CachingKeyring` wraps it with a 30 second TTL and 1024-entry capacity.
- Envelope engine: `encryption/envelope.New(cachingKeyring, aesgcm.New())`; key store: `encryption/postgres.Store` with schema `infrastructure` and table `encryption_keys` including the native tombstone table `infrastructure.encryption_keys_tombstones`.
- DEK scopes:
  - `patient`: subject-scoped erasable DEK keyed by opaque `patient_id`; created only by `RegisterPatient` via `CreateKey`, read via `GetActiveKey` or version-pinned `GetKey`, destroyed with tombstone by `ErasePatient` via `DestroyKeys`.
  - `consultation`: rotatable DEK keyed by `consultation_id`; created by `OpenConsultation` via `CreateKey`, rotated via `RotateKey`, and never tombstoned.
  - `kiosk_token`: reusable non-tombstoned rotatable DEK keyed by opaque `kiosk_id`; issued with `CreateKey`, rotated with `RotateKey`, and revoked with `DeleteKeys` so the same identifier can be issued again.
- Event codecs use `eventmap-gen -custom` for every `@encrypt` field and a stack-scoped `SessionCache` per batch codec call (`defer sessions.Close()`). `@encrypt(erasable)` decode maps `ErrKeyNotFound` to the zero value; `@encrypt(rotatable)` decode fails fast when a key version is missing.
- `Consultation` snapshots use a `snapshot.Codec` wire DTO carrying per-field ciphertext and key version metadata because the aggregate mixes erasable and rotatable fields.
- `FollowUp` snapshots use a `snapshot.Codec` wire DTO that keeps non-PII metadata readable and encrypts `instructions` under the shared `patient` DEK; decoding zero-redacts instructions when the patient key is missing or destroyed so post-erasure snapshot loads succeed with metadata intact.
- Scheduling a follow-up encrypts `instructions` with the shared `patient` DEK via `GetActiveKey` only; `IsDestroyed` distinguishes tombstoned erased patients (`encryption.ErrKeyDestroyed`, HTTP 410) from unknown patients (`encryption.ErrKeyNotFound`, HTTP 404).
- `patient_directory.phone_bidx` is an HMAC-SHA256 blind index over the canonicalized phone value (trimmed and lowercased) using the dedicated `PHONE_BLIND_INDEX_SECRET` runtime secret, which is distinct from KEK material. Empty or erased phone values store SQL `NULL` in `phone_bidx`.
- Runtime key configuration: `KEK_LOCAL_KEY` supplies the base64-encoded 32-byte local KEK material, `KEK_ID` defaults to `kek/local`, and `AUTH_HMAC_SECRET` supplies the HTTP bearer-token signing secret. `DATABASE_URL` is required, and `POOL_MAX_CONNS` overrides the default pool size of 20.

## Messaging and Policies

- Watermill `gochannel` provides the in-process cross-context broker with persistent messages, context preservation, and publish-until-ack delivery.
- Outbound ACL relays are `consumer.Reactor` handlers registered on a consumer `Daemon` using schema-qualified `infrastructure.consumer_*` tables. They translate reception domain events into versioned Protobuf integration contracts on Watermill topics. They start from the beginning for deterministic test replay and skip decryption of non-PII events.
- Consultation inbound ACL subscriber handlers run on a Watermill router and dispatch pure policy-driven commands (`OpenConsultation`, `RedactPatientConsultation`) through `command.Bus`.
- Watermill router resilience: permanent invalid contract failures (`ErrInvalidContract`) route to the `clinic-queue.dead-letter` poison topic; transient non-rejected handler failures retry up to 5 times with exponential backoff (10ms initial, 250ms max, multiplier 2) before dead-lettering, while rejected policy commands are not retried.
- Direct policy reactor and inbound ACL wiring is test-traced only in `integration_test/` using `eventsalsa.dev/choreo/trace`; production packages contain zero `choreo` imports.

## HTTP Edge and Runtime

- HTTP delivery uses `net/http` with `protojson` (`UseProtoNames: true`, `EmitUnpopulated: true`) for query responses and Protobuf messages for commands and queries.
- HMAC-SHA256 bearer tokens carry `sub`, `role`, and `exp`. Valid roles are `receptionist`, `privacy_officer`, and `clinician`. Missing, invalid, or expired tokens return `401`; disallowed roles return `403`. The server reads the signing secret from `AUTH_HMAC_SECRET`; tests inject a test secret.
- Role authorization: receptionist may manage patients and queue entries and kiosk tokens; privacy officer may erase patients; clinician may manage consultations and follow-ups. `ErasePatient` requires `privacy_officer`.
- Follow-up endpoints (clinician only): `POST /v1/follow-ups` returns `201 Created` on schedule/noop, `POST /v1/follow-ups/{id}/cancel` returns `204 No Content`, and `GET /v1/follow-ups/{id}` returns `protojson` `FollowUpView`.
- The HTTP server listens on `HTTP_ADDR` (default `:8080`). Billing key rotation is exposed at `POST /v1/consultation-billing/{consultation_id}/rotate` for clinicians; it accepts a JSON object body and returns `{"consultation_id": "...", "key_version": N}`.
- Command bus middleware order (outermost first): `command.ObservabilityMiddleware`, `command.DisallowNestedCommandMiddleware`, optional inner middlewares, `command.RetryMiddleware`.
- Query bus middleware order: `query.ObservabilityMiddleware`, `query.DisallowInCommandMiddleware`.
- Explicit `pgx.Tx` / `DBTX` executors are passed through call signatures; no transaction handles are stored in `context.Context`.
- `pgxpool` sizing: server default `MaxConns = 20` (overridable with `POOL_MAX_CONNS`); integration tests use `MaxConns = 40` to leave headroom for HTTP handlers, consumer daemon polling, and Watermill router concurrency.
