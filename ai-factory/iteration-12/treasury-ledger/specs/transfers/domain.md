# Transfers Bounded Context

## Domain Rules

1. A transfer is identified by a unique `transfer_id` and moves a positive `amount_cents` (`> 0`) from `source_account_id` to a distinct `destination_account_id` (`source_account_id != destination_account_id`).
2. `currency` must be a valid 3-letter uppercase ISO 4217 code (e.g., `USD`, `EUR`, `GBP`) and defaults to strict exact-match checks downstream in `ledger`.
3. `account_number` and `routing_number` are required non-empty strings on initiation and represent sensitive banking details protected with rotatable envelope encryption (`@encrypt(rotatable)`). Neither field may appear in plaintext in databases, snapshots, broker messages, read models, or logs.
4. Read model `transfer_views` stores only a masked account hint (last 4 digits of `account_number`, e.g., `****6789`), never plaintext `account_number` or `routing_number`.
5. `external_reference` must be non-empty on initiation and uniquely identifies the operator's transfer intent for deduplication.
6. A newly initiated transfer enters state `pending` via `TransferInitiated`.
7. `RecordSettlement` transitions a `pending` transfer to `settled` via `TransferSettled`, recording `provider_event_id` and `settled_at`.
8. If `RecordSettlement` is called again for an already `settled` transfer with the same `provider_event_id`, the command succeeds as an idempotent `noop` without emitting a duplicate event or republishing the integration contract.
9. If `RecordSettlement` is called for an already `settled` transfer with a different `provider_event_id`, or for a `failed` or non-existent transfer, the command is rejected.
10. `RecordTransferFailure` transitions a `pending` transfer to `failed` via `TransferFailed`, recording `provider_event_id`, non-empty `reason`, and `failed_at`.
11. If `RecordTransferFailure` is called again for an already `failed` transfer with the same `provider_event_id`, the command succeeds as an idempotent `noop`.
12. If `RecordTransferFailure` is called for an already `settled` transfer or a non-existent transfer, the command is rejected.
13. Inbound settlement and failure callbacks from `PaymentProvider` must pass webhook HMAC-SHA256 signature and timestamp replay verification at the delivery edge before command dispatch. Invalid or missing signatures are rejected uniformly with HTTP `401` and never mutate aggregate state.
14. `TransferSettled` publishes the immutable versioned integration contract `transfers.integration.transfer_settled.v1` containing only non-sensitive settlement fields (`transfer_id`, `source_account_id`, `destination_account_id`, `amount_cents`, `currency`, `provider_event_id`, `settled_at`).
15. Read freshness SLA: `transfer_views` is updated inline inside the same PostgreSQL transaction as `TransferInitiated`, `TransferSettled`, and `TransferFailed` (strongly consistent on read-after-write).
