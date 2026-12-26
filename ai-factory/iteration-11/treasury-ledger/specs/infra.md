# Infrastructure & Runtime Profile (`treasury-ledger`)

This document records non-default runtime, persistence, messaging, encryption, and deployment choices for `treasury-ledger`.

## 1. Persistence & Schema Isolation

- **Style:** Event-Sourced persistence for both `transfers` and `ledger` using `eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, `eventsalsa.dev/cqrs/persistence/postgres`, and `eventsalsa.dev/consumer`.
- **PostgreSQL schemas (single instance, `postgres:17-alpine`):**
  - `transfers`: `events`, `stream_heads`, `snapshots`, `consumer_*`, and `transfer_views`
  - `ledger`: `events`, `stream_heads`, `snapshots`, `consumer_*`, `account_balances`, and `ledger_entries`
  - `infrastructure`: `encryption_keys` and `encryption_keys_tombstones` (`eventsalsa.dev/encryption/postgres`)
- **Snapshots:** Snapshot every `10` events per aggregate stream (`Transfer`, `Account`, `JournalEntry`). Snapshot payloads containing sensitive banking details (`Transfer`) use `[snapshot.Gzip(), encryptTransformer]` ordering via `snapshot.Codec`/`PayloadTransformer`.
- **Partitioning:** Unpartitioned `events` tables (`PartitionStrategyNone`) for Release 1; revisit partitioning once event volume warrants range partitions.
- **Migrations:** Global `services/backend/migrations/` managed by `goose`.
- **Pools:** Shared `*pgxpool.Pool` sized for `>= NumDaemons * (1 + max concurrent handlers) + Headroom` (default `MaxConns: 20` locally) with `idle_in_transaction_session_timeout = 30s`.

## 2. Messaging & Broker (`NATS JetStream`)

- **Broker:** Real NATS JetStream (`nats:2-alpine`, `-js -sd /data -m 8222`).
- **Stream & Topics:**
  - Stream `TREASURY_EVENTS` (file storage, `WorkQueue`/`Limits` retention) bound to subject prefix `transfers.integration.>`
  - Published contract topic: `transfers.integration.transfer_settled.v1`
  - Poison/DLQ subject: `eventsalsa.poison` (durable JetStream consumer/stream storing raw ciphertext/bytes metadata-only)
- **Relay topology:** Sequential `consumer.Reactor` in `cmd/worker` tails `transfers.events` and publishes `transfers.integration.transfer_settled.v1` (Protobuf wire payload, `application/protobuf`, `MetaEncryption: none` because sensitive banking fields are omitted from the contract).
- **Consumer topology:** Separate `consumer.Daemon` per bounded-context store using schema-qualified `transfers.consumer_*` and `ledger.consumer_*` tables (`LeaderStrategyLease`, `DispatcherStrategyPoll`), started inside `cmd/worker`.
- **Middleware order (Watermill router):** `PoisonQueueWithFilter` -> bounded `Retry` (exempting `context.Canceled`, `context.DeadlineExceeded`, `command.IsRejected`, permanent decode/AAD errors) -> `Recoverer` -> Handler.

## 3. Envelope Encryption & Secrets

- **Sensitive fields:** `TransferInitiated.account_number` and `TransferInitiated.routing_number` (`@encrypt(rotatable)`).
- **KEK provider:** `kek/local` loaded from base64-encoded env key (`TREASURY_KEK_KEY`, `TREASURY_KEK_ID`, defaulting to dev-only key ONLY when explicitly configured in local Compose — never hardcoded in production code paths). Production swaps in KMS (`awskms`/`gcpkms`) via `bootstrap`.
- **DEK scope:** `transfer` / `<transfer_id>` (version-pinned rotatable DEKs in `infrastructure.encryption_keys`).
- **Caching:** `kek.NewCachingKeyring` with short TTL (5m) and bounded capacity (1024 entries).
- **Logging:** Structured JSON logs (`log/slog`) must never log raw account numbers, routing numbers, webhook signatures, or encryption keys.

## 4. Edge Security & Authentication

- **REST API (`cmd/server`, `:18200`):** Thin `ogen` HTTP handlers delegating to `command.Bus` and `query.Execute[R]`. Authenticated with bearer token / API key verified fail-closed in `ogen` `SecurityHandler` before bus dispatch (`401`/`403` distinct).
- **Settlement webhook (`POST /webhooks/payment-provider/settlement`):** Verifies `X-Webhook-Signature` using HMAC-SHA256 against the raw request body with constant-time comparison (`hmac.Equal`) and configured `WEBHOOK_HMAC_SECRET`. Invalid or missing signatures return uniform `401 Unauthorized` without disclosing details.
- **Health endpoint (`GET /healthz`):** Unauthenticated liveness probe.

## 5. Runtime Topology & Local Compose (`iter11-treasury-ledger`)

- **`cmd/server`:** HTTP REST server + webhook ingress (`127.0.0.1:18200`).
- **`cmd/worker`:** Runs `transfers` `consumer.Daemon` (JetStream relay + notification reactor), `ledger` `consumer.Daemon`, and Watermill NATS JetStream router/subscriber for `transfers.integration.transfer_settled.v1`.
- **Compose ports (`18200-18249`):** API `18200`, PostgreSQL `18201`, NATS client `18202`, NATS monitor `18203`.
