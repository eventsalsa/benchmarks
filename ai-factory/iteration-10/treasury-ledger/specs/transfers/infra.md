# Transfers Infrastructure Overrides

1. **Persistence style:** Event-Sourced using `eventsalsa.dev/store` and `eventsalsa.dev/snapshot` in PostgreSQL schema `transfers` (`transfers.events`, `transfers.stream_heads`, `transfers.snapshots`, `transfers.consumer_*`). `Transfer` snapshots are written every 3 events (`snapshot every 3`) with `[Gzip, encrypt]` payload transformer ordering when encrypting the full aggregate snapshot under the transfer's subject DEK. `eventmap-gen` generates compile-time upcasters via `-upcast TransferSettled.v1->v2`.
2. **Idempotency enforcement:** Cross-aggregate `idempotency_key` uniqueness is enforced inside the write transaction by a unique constraint on `transfers.transfer_idempotency_keys(idempotency_key)`.
3. **Atomic settlement fan-out:** A single `consumer.TxReactor` subscribing to `TransferSettled` (schema-qualified `transfers.consumer_*` tables) writes all three messages atomically into `infrastructure.outbox_messages` (`watermill-sql/v4` with `forwarder.NewPublisher`, `BYTEA` payload column, `InitializeSchema: false`) inside the exact same PostgreSQL transaction as the consumer checkpoint:
   - the `transfers.integration.transfer_settled.v1` integration contract message (backward-compatible for existing v1 consumers),
   - the `transfers.integration.transfer_settled.v2` integration contract message (with `external_settlement_ref`, `settlement_rail`, `settlement_batch_id`), and
   - the `transfers.command.notify_customer_of_settlement.v1` internal command message.
4. **Encryption & blind index:**
   - DEK scope: `transfer_banking`, keyed by `transfer_id` (opaque UUID), stored in `infrastructure.encryption_keys` with erasure tombstones in `infrastructure.encryption_keys_tombstones`.
   - KEK provider: configurable local AES-256-GCM keyring via environment variable (`TRANSFERS_KEK_ID`, `TRANSFERS_KEK_KEY_BASE64`) for local/containerized runs, wrapped in `kek.CachingKeyring` (TTL 5m, max entries 1024). Post-commit cache invalidation runs immediately after `EraseTransferBankingDetails` commits.
   - Blind index: `transfer_summaries.account_number_bidx` (nullable `TEXT`, indexed where `NOT NULL`) stores an HMAC-SHA256 digest of the canonicalized (trimmed, whitespace-collapsed, hyphen-stripped) `beneficiary_account_number` using a dedicated secret (`TRANSFERS_BLIND_INDEX_SECRET`). Set to `NULL` on erasure.
5. **Signed payment-provider webhooks:**
   - Exposed at `POST /webhooks/payment-provider` in the delivery layer (unauthenticated by operator bearer token; protected by HMAC-SHA256 signature verification over `<timestamp>.<raw_request_body>` using `PAYMENT_PROVIDER_WEBHOOK_SECRET`, header `X-Provider-Signature` requiring `sha256=` prefix, plus `X-Provider-Timestamp` skew check of 5 minutes).
   - Invalid signatures, stale timestamps, or malformed payloads return uniform `401 Unauthorized` / `400 Bad Request` responses without leaking internal error taxonomy.
   - Verified webhooks map exclusively to `RecordProviderSettlement` or `RecordProviderFailure` via `command.Bus`.
6. **Notification & provider outbound gateways:**
   - Implemented in `internal/component/transfers/infra/gateways/` with injected `http.Client` transports configured via `PAYMENT_PROVIDER_BASE_URL` and `NOTIFICATION_GATEWAY_BASE_URL` (with bounded timeouts).
   - Local containerized stack mounts a lightweight mock HTTP stub container (or Venom-observable endpoint) for `PaymentProvider` and `NotificationGateway` so end-to-end delivery is verified without external network dependencies.
