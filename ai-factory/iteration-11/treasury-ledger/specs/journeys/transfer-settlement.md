# Transfer Settlement Journey

Cross-context orchestration connecting `transfers` and `ledger` when a payment provider confirms settlement of a treasury transfer.

## Flow & Consistency

1. `transfers` commits `TransferSettled` as the authoritative settlement fact inside the `transfers` schema.
2. The `transfers` worker relays `transfers.integration.transfer_settled.v1` over NATS JetStream to `ledger` with opaque identifiers only (no encrypted banking details cross the broker boundary).
3. `ledger` consumes the contract via `TransferSettled Inbound ACL` and dispatches `PostSettlementEntry`, atomically committing one balanced `JournalEntry` and updating `account_balances` and `ledger_entries` inline.
4. In parallel, `CustomerNotificationPolicy` invokes `NotificationService` via the `Notification Outbound ACL` to emit the customer notification event.

## Delivery & Idempotency Expectations

5. Both the webhook handler in `transfers` and the contract subscriber in `ledger` are idempotent under duplicate deliveries, so retries and redeliveries never post duplicate ledger entries or duplicate settlement events.
6. Local E2E settlement propagation across NATS JetStream completes within 5 seconds under normal Compose stack load.
