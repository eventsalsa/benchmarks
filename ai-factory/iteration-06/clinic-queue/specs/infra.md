# Clinic Queue Infrastructure Profile

This specification pins operational parameters and overrides beyond stack defaults for the `clinic-queue` modular monolith.

## Persistence & Schemas

1. Both `reception` and `consultation` bounded contexts are Event-Sourced using `eventsalsa.dev/store/postgres`, `eventsalsa.dev/snapshot/postgres`, and `eventsalsa.dev/cqrs/persistence/postgres` over a single PostgreSQL database.
2. Event stores, stream heads, snapshots, read models, and consumer coordination tables are schema-qualified per bounded context: `reception.*` and `consultation.*`.
3. Shared envelope encryption metadata resides in `infrastructure.encryption_keys` and `infrastructure.encryption_keys_tombstones` (`eventsalsa.dev/encryption v0.3.0`, applied as `services/backend/migrations/002_encryption_keys.sql` and `003_encryption_keys_tombstones.sql` from upstream `001_encryption_keys.sql` and `002_encryption_keys_tombstones.sql`).
4. Snapshot retention uses `SchemaVersion = 1` per aggregate stream in `reception.snapshots` and `consultation.snapshots`. `Patient` snapshots use `[snapshot.Gzip(), encryptTransformer]` keyed by `meta.StreamID`; `Consultation` snapshots use a custom `snapshot.Codec` wire DTO keeping non-PII routing fields plaintext and encrypting `notes` per field under scope `patient` keyed by `patient_id`.

## Cross-Context Messaging & DLQ

1. Event-Sourced outbound relays (`consumer.Reactor`) in `reception` publish `reception.integration.patient_called.v1` directly to Watermill without a separate SQL outbox table.
2. The monolith uses Watermill's in-process `gochannel` pub/sub transport inside `bootstrap` for topic routing; topic names follow `<context>.integration.<event>.v1`.
3. Watermill `Router` middleware runs outermost-first: `middleware.PoisonQueueWithFilter` (routing permanent/exhausted messages to `<topic>.dlq`) -> bounded `middleware.Retry` (max 3 retries, skipping `command.IsRejected(err)` and permanent decode errors) -> `middleware.Recoverer`.
4. `consumer.Reactor` relays use `WithMaxRetries(3)` and `WithPoisonHandler` forwarding exhausted messages to the dead-letter sink.

## Encryption, KEK & Blind Indexes

1. Local/test environments use `kek/local` wrapped in `kek.NewCachingKeyring` (`TTL: 5m`, `MaxEntries: 1024`) with `envelope.New(cachingKeyring, aesgcm.New())`; production deployments substitute KMS-backed KEK providers via configuration without altering domain or codec packages.
2. DEK scope `patient` holds non-rotatable subject-scoped keys (`scope_id = patient_id`), created exclusively in `reception.RegisterPatient`. Secondary-aggregate writes in `consultation` load keys strictly via `GetActiveKey` and never create keys.
3. Exact-match contact lookup in `reception.patients` uses nullable `UNIQUE` columns `email_bidx` and `phone_bidx` computed with `hash.NewHMACHasher` using a dedicated HMAC secret distinct from all DEKs and KEKs. Email inputs are canonicalized with `TrimSpace` + `ToLower`; phone inputs strip formatting whitespace, hyphens, and parentheses while preserving digits and optional leading `+`. Empty values store SQL `NULL`, never `HMAC("")`.

## Connection Pools & Consumer Coordination

1. `pgxpool` uses `pgx.QueryExecModeExec` for PgBouncer transaction-pool compatibility and sets `idle_in_transaction_session_timeout = '30s'`.
2. Consumer daemons use `consumer.LeaderStrategyLease` with `consumer.DispatcherStrategyPoll` and schema-qualified coordination tables (`reception.consumer_*`, `consultation.consumer_*`).
3. Cumulative pool sizing satisfies `MaxConns >= NumDaemons * (1 + MaxConcurrentHandlers) + Headroom`; single-node runtime and integration suites configure `MaxConns = 24` providing ample headroom for the `reception` and `consultation` consumer daemon budget (`consumer v0.8.2` executes one goroutine per registered handler; `MaxConcurrentHandlers = 2` is the configured sizing budget per daemon).
