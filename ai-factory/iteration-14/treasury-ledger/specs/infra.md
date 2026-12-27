# Infrastructure & Operational Overrides (`specs/infra.md`)

Single source of truth for runtime architecture choices governing both `transfers` and `ledger`.

## 1. Persistence & Event Sourcing

- **Style:** Event Sourcing with PostgreSQL (`eventsalsa.dev/store/postgres`, `eventsalsa.dev/snapshot/postgres`, `eventsalsa.dev/cqrs/persistence/postgres`, `eventsalsa.dev/consumer`).
- **Tables & schema isolation:** Each bounded context owns its isolated PostgreSQL schema (`transfers.*`, `ledger.*`) managed via per-BC `goose` migrations under `services/backend/internal/component/<ctx>/infra/migrations/`:
  - Event store: `<ctx>.events`, `<ctx>.stream_heads` (unpartitioned for v1).
  - Snapshots: `<ctx>.snapshots` (Gzip-compressed; `transfers.Transfer` snapshots use `[Gzip, encrypt]` ordering with a per-field wire DTO so non-sensitive fields and encrypted bank details remain cleanly separated).
  - Consumer coordination: `<ctx>.consumer_instances`, `<ctx>.consumer_assignments`, `<ctx>.consumer_checkpoints`, `<ctx>.consumer_leader_leases`.
  - Encryption keystore (`transfers` only): `transfers.encryption_keys`, `transfers.encryption_keys_tombstones`.
  - DLQ tables: `<ctx>.dlq_entries`, `<ctx>.dlq_archive` (unpartitioned for v1; partitioning deferred until archive volume warrants it).
  - Inline projections & uniqueness tables (Release 2 additive migrations preserve all Release 1 rows):
    - `transfers.transfer_summaries` (`UNIQUE (idempotency_key)`, Release 2 additive columns: `requires_approval`, `approved_by`, `approval_reason`, `approved_at`, `rejected_by`, `rejection_reason`, `rejected_at`, `reversed_by`, `reversal_reason`, `reversed_at`, `reversal_journal_entry_id`).
    - `ledger.account_balances` (`UNIQUE (code)` enforcing `OpenAccount` uniqueness and atomic status/currency checks for `PostJournalEntry`).
    - `ledger.journal_entries` (`UNIQUE (idempotency_key)`, Release 2 additive columns: `entry_type` backfilled as `'settlement'` when `source_transfer_id IS NOT NULL` else `'manual'`, nullable `reverses_entry_id`, index on `(entry_type, posted_at DESC)`, index on `(currency, posted_at DESC)`) and `ledger.journal_lines` (FK to `ledger.journal_entries` and `ledger.account_balances`, index on `(account_id, entry_id)`).
- **Roles & connection pooling:**
  - `app_migrator` (`LOGIN`) runs `goose` migrations exclusively as a dedicated job/step (`migrate` service in E2E/local) — never inside runtime `api` or `worker` containers.
  - `app_rw` / `app_ro` (`LOGIN NOINHERIT`) serve API command/query pools via transaction-scoped `SET LOCAL ROLE <ctx>_rw` / `<ctx>_ro`.
  - `transfers_worker` and `ledger_worker` (`LOGIN INHERIT`, member of `<ctx>_rw` only) serve dedicated per-BC `consumer.Daemon` pools using `LeaderStrategyLease` and `DispatcherStrategyPoll` (PgBouncer transaction-pooling safe).
  - Pool sizing: minimum `max_conns >= 8` per daemon pool and `>= 10` on API pools; `idle_in_transaction_session_timeout = 10s`.
- **Snapshot policy:** `transfers.Transfer` every 5 events, `ledger.Account` every 10 events, `ledger.JournalEntry` every 5 events. `BestEffortSnapshotSave: false` (snapshot save failures roll back atomically).
- **Event codecs & upcasting:** Generated reproducibly via `eventmap-gen` (`//go:generate` inside `<ctx>/infra/persistence/`). `transfers` passes `-custom` for encrypted fields (`destination_account_number`, `destination_routing_number`) and `-upcast` for `TransferInitiated v1 -> v2` (decryption executes before upcasting). `ledger` passes `-upcast` for `JournalEntryPosted v1 -> v2`.

## 2. Messaging, Outbox & DLQ

- **Broker:** NATS JetStream (`nats:2.14-alpine`) via Watermill (`github.com/ThreeDotsLabs/watermill` + `github.com/ThreeDotsLabs/watermill-nats/v2`).
- **JetStream stream & subjects:**
  - Stream `TREASURY_EVENTS` covering subjects:
    - `transfers.integration.transfer_settled.v1`
    - `transfers.integration.customer_notified.v1`
    - `transfers.integration.transfer_reversed.v1`
    - `transfers.integration.customer_reversal_notified.v1`
    - `ledger.integration.journal_entry_posted.v1`
    - `ledger.integration.journal_entry_posted.v2`
- **Publication:** Event-Sourced `consumer.Reactor` relays in `cmd/worker` read settled domain events directly from `<ctx>.events` (starting from head on initial boot; awaiting `Daemon.WaitReady`), map them via Outbound ACLs to Protobuf integration contracts, stamp canonical `eventsalsa.dev/cqrs/messaging` headers, and publish onto JetStream.
- **Consumption:** Watermill subscribers in `cmd/worker` consume peer contracts with outermost-first middleware: `Durable DLQ -> Bounded Retry (3 retries, exponential backoff) -> Panic Recoverer -> Inbound ACL Handler`. `context.Canceled` and `context.DeadlineExceeded` are never poisoned to DLQ.
- **DLQ:** Decoupled `<ctx>.dlq_entries` / `<ctx>.dlq_archive` via `eventsalsa.dev/dlq/postgres`, wired into `cmd/dlq` operator CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) using explicit `RoleScopedPool` (`<ctx>_rw`). Redrive replays raw payloads/metadata via Watermill publisher using two-phase `Redrive`.

## 3. Field Encryption & Confidentiality

- **Algorithm & KMS/KEK profile:** `eventsalsa.dev/encryption` envelope encryption (AES-256-GCM) with a rotatable local KEK ring loaded from `ENCRYPTION_KEK_ID` and `ENCRYPTION_KEK_BASE64` (32-byte key; fail-fast on missing/invalid key; optional historical KEK JSON map `ENCRYPTION_PREVIOUS_KEKS_JSON` for rotation). Production deployments swap the KEK provider for cloud KMS without changing domain or codec code.
- **Subject DEK lifecycle (`erasable`):**
  - `transfers.TransferInitiated` (`v1` and `v2`) encrypts `destination_account_number` and `destination_routing_number` with a subject-scoped DEK keyed by `transfer_id`.
  - `CreateKey` runs strictly inside `InitiateTransfer`'s write transaction; all subsequent encodes/decodes use `GetActiveKey` (never resurrecting tombstoned keys) and `IsDestroyed` to redact erased subjects cleanly during replay.
  - `EraseBankDetails` atomically executes `DestroyKeys`, `snapshot.Store.Delete`, and event append inside one write transaction, followed by post-commit `CachingKeyring.Invalidate()`.
  - `kek.CacheConfig.TTL = 30s` bounds cross-replica erasure convergence.
- **Wire & log confidentiality:**
  - Cross-context Protobuf contracts (`transfer_settled.v1`, `transfer_reversed.v1`, `journal_entry_posted.v1`, `journal_entry_posted.v2`, `customer_notified.v1`, `customer_reversal_notified.v1`) carry zero sensitive bank account or routing numbers.
  - Structured JSON logs (`log/slog`) never log request bodies, account numbers, routing numbers, webhook secrets, or JWT tokens.
  - REST read models return only `destination_account_last4` (never full account or routing numbers).

## 4. Edge Transport, Auth, RBAC & Webhook Security

- **Contracts:**
  - OpenAPI 3.0 specification in `contracts/openapi/treasury-ledger/v1/openapi.yaml` generating server stubs into `services/backend/internal/delivery/openapi/` via `go tool ogen`.
  - Protobuf public contracts (all three categories, no Go/Proto hybrid) in `contracts/protos/<ctx>/{commands,queries,events}/{v1,v2}/` generating Go stubs into `services/backend/internal/component/<ctx>/public/{commands,queries,events}/{v1,v2}/` via `go tool buf generate`.
- **REST API authentication & RBAC:**
  - Ed25519 bearer JWT verified using public key `AUTH_JWT_PUBLIC_KEY_PEM` (runtime API holds no signing private key). No test bypass headers or flags.
  - Roles claim (`roles: []string`) checked explicitly against **every** generated `ogen` operation:
    - `treasury_operator`: `initiateTransfer`, `listTransfers`, `getTransfer`, `cancelTransfer`, `openAccount`, `listAccounts`, `getAccount`, `closeAccount`, `postJournalEntry`, `listLedgerEntries`, `getLedgerEntry`.
    - `treasury_approver`: `approveTransfer`, `rejectTransfer`, `reverseTransfer`, `listTransfers`, `getTransfer`, `listAccounts`, `getAccount`, `listLedgerEntries`, `getLedgerEntry`.
    - `finance_viewer`: `listAccounts`, `getAccount`, `listLedgerEntries`, `getLedgerEntry`.
    - `treasury_viewer` *(Release 1 backward compatibility)*: `listTransfers`, `getTransfer`, `listAccounts`, `getAccount`, `listLedgerEntries`, `getLedgerEntry`.
    - `compliance_officer`: `eraseTransferBankDetails`, `getTransfer`.
  - Unauthenticated calls return opaque `401`; unauthorized role calls return opaque `403`; business refusals (including self-approval and non-reversible transfer attempts) return opaque `4xx` (`400`/`404`/`409`/`422`) without exposing internal errors, stack traces, or SQL states.
- **Webhook authentication (`POST /v1/webhooks/payment-provider/settlement`):**
  - Verifies `X-Signature-Timestamp` (Unix seconds, max clock skew `5m`) and `X-Signature` (`sha256=<hex HMAC-SHA256>` over `<timestamp>.<raw_body>` with `PAYMENT_WEBHOOK_SECRET`) using constant-time `hmac.Equal` **before** command dispatch.
  - Missing, malformed, stale, or mismatched signatures return uniform opaque `401`.
  - Raw request body is captured safely (size-limited to `1 MiB`) prior to JSON decoding.
- **Outbound `PaymentProvider` adapter:** Isolated in `transfers/infra/gateways/` behind a port with `http.RoundTripper` / base URL injected from `bootstrap` (`PAYMENT_PROVIDER_URL`), using bounded HTTP client timeout (`PAYMENT_PROVIDER_TIMEOUT`, default `5s`).

## 5. Runtime Configuration (Fail-Fast Env Contract)

- **API (`cmd/server`):** `HTTP_ADDR`, `LOG_LEVEL`, `APP_RW_DATABASE_URL`, `APP_RO_DATABASE_URL`, `NATS_URL`, `AUTH_JWT_PUBLIC_KEY_PEM`, `PAYMENT_WEBHOOK_SECRET`, `ENCRYPTION_KEK_ID`, `ENCRYPTION_KEK_BASE64`, `TRANSFER_APPROVAL_THRESHOLD_MINOR` (optional integer `>= 0`, default `1000000`).
- **Worker (`cmd/worker`):** `LOG_LEVEL`, `TRANSFERS_WORKER_DATABASE_URL`, `LEDGER_WORKER_DATABASE_URL`, `NATS_URL`, `ENCRYPTION_KEK_ID`, `ENCRYPTION_KEK_BASE64`, `PAYMENT_PROVIDER_URL`, `PAYMENT_PROVIDER_TIMEOUT`.
- **Migrator job (`migrate`):** `APP_MIGRATOR_DATABASE_URL` (executed exclusively by a separate Compose/job container, never present in `api` or `worker`).
- **DLQ CLI (`cmd/dlq`):** `APP_RW_DATABASE_URL`, `NATS_URL`, `-context <transfers|ledger>` (scopes pool via `RoleScopedPool(<ctx>_rw)`).
- **Redaction:** Secret values (DSNs, KEKs, webhook secrets, keys) are never printed in startup errors or logs.
