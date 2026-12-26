# Ledger Bounded Context

## Domain Rules

1. A treasury account is identified by a unique `account_id` with a non-empty `owner_name`, a valid 3-letter uppercase ISO 4217 `currency`, and non-empty `account_number` and `routing_number`.
2. `account_number` and `routing_number` on `AccountOpened` are sensitive banking details protected with rotatable envelope encryption (`@encrypt(rotatable)`). Neither field may appear in plaintext in databases, snapshots, broker messages, read models, or logs.
3. Read model `account_balances` stores only a masked account hint (last 4 digits of `account_number`, e.g., `****6789`) alongside `balance_cents` and `currency`, never plaintext banking numbers.
4. Attempting to open an account that already exists (`account_id` already initialized) or has invalid fields is rejected.
5. `PostTransferEntry` is an internal policy-only command triggered exclusively by `SettlementPolicy` upon receiving `transfers.integration.transfer_settled.v1`.
6. Each `JournalEntry` uses `transfer_id` as its idempotency identity (stream ID derived deterministically from `transfer_id`). Re-delivering `transfers.integration.transfer_settled.v1` for an already-posted `transfer_id` succeeds as an idempotent `noop` without modifying balances or emitting a duplicate `JournalEntryPosted` event or notification.
7. Every posted `JournalEntry` represents a balanced double-entry posting for a positive `amount_cents` (`> 0`): a debit leg of `-amount_cents` on `source_account_id` and a credit leg of `+amount_cents` on `destination_account_id`, so the sum of legs equals `0`.
8. Both `source_account_id` and `destination_account_id` must exist in `ledger` and match the entry's `currency`; otherwise `PostTransferEntry` is rejected.
9. `source_account_id` and `destination_account_id` must be distinct (`source_account_id != destination_account_id`).
10. `JournalEntryPosted` atomically updates both `account_balances` (decrementing `source_account_id` by `amount_cents`, incrementing `destination_account_id` by `amount_cents`) and `ledger_entries` (inserting both debit and credit legs) inside the same PostgreSQL transaction via inline projections.
11. `JournalEntryPosted` publishes `ledger.integration.notification_requested.v1` via `"Notification Outbound ACL"` strictly after the balanced ledger entry commits, so customers are notified only for settled and posted transfers.
12. Read freshness SLA: `account_balances` and `ledger_entries` are updated inline inside the same PostgreSQL transaction as `AccountOpened` and `JournalEntryPosted` (strongly consistent after commit). Asynchronous cross-context propagation from `transfers.RecordSettlement` to `ledger` balance update completes within 2 seconds in normal operation.
