# Transfers Domain Rules

The `transfers` bounded context owns the lifecycle of outbound treasury transfers, encrypted beneficiary banking details, and payment-provider settlement outcomes.

## Initiation Rules

1. A transfer amount MUST be strictly positive (`amount_cents > 0`).
2. A transfer's `source_account_id` and `destination_account_id` MUST be distinct valid UUIDs.
3. Supported currencies are `USD` and `EUR` (exact uppercase ISO 4217 code), and the transfer currency MUST match both the source and destination account currencies when provided/verified.
4. Beneficiary banking details (`account_number` and `routing_number`) MUST be non-empty after trimming whitespace; `account_number` MUST be 6 to 34 ASCII alphanumeric characters and `routing_number` MUST be 6 to 11 ASCII alphanumeric characters.
5. Each `InitiateTransfer` command carries an `idempotency_key`; repeating `InitiateTransfer` with the same key and transfer ID returns an idempotent no-op without appending a duplicate event.
6. A newly initiated transfer starts in status `PENDING`.

## Settlement Callback Rules

7. Settlement callbacks from the payment provider enter exclusively through the `PaymentProvider Webhook ACL` and translate into `RecordSettlementCallback`. Invalid, malformed, or missing webhook signatures are rejected uniformly before any command executes without disclosing internal details.
8. Callbacks MUST reference an existing transfer; unknown transfer IDs are rejected with `ErrTransferNotFound`.
9. Transitioning a `PENDING` transfer to `SETTLED` records `TransferSettled` with the provider reference and settlement timestamp.
10. Transitioning a `PENDING` transfer to `FAILED` records `TransferFailed` with the provider reference, non-empty failure reason, and timestamp. Failed or rejected transfers MUST never post a ledger entry or emit a customer settlement notification.
11. Repeating a settlement callback for an already `SETTLED` transfer is an idempotent no-op and emits no additional events.
12. Applying a settlement outcome to an already `FAILED` transfer is rejected with `ErrTransferAlreadyFailed`.
13. Concurrent updates to the same transfer are serialized via optimistic concurrency control on the aggregate stream version.

## Data Protection & Published Contract Rules

14. Sensitive beneficiary banking details (`account_number` and `routing_number`) are marked `@encrypt(rotatable)` on `TransferInitiated` and MUST never be stored in plaintext in database rows, snapshots, broker messages, or structured logs.
15. Read projections and API responses for transfers expose masked banking metadata (such as last 4 characters) rather than raw account or routing numbers.
16. The published integration contract `transfers.integration.transfer_settled.v1` contains only opaque identifiers (`transfer_id`, `source_account_id`, `destination_account_id`), `amount_cents`, `currency`, `provider_reference`, and `settled_at`—never beneficiary banking details.
17. On `TransferSettled`, `CustomerNotificationPolicy` invokes `NotificationService` via the `Notification Outbound ACL` using only non-sensitive transfer summary attributes.

## Read Freshness

18. The `transfer_views` projection is updated `inline` in the same database transaction as the transfer event, so transfer reads reflect committed state immediately.
