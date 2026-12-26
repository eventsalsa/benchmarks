# Ledger Infrastructure Overrides

1. **Persistence style:** Event-Sourced using `eventsalsa.dev/store` and `eventsalsa.dev/snapshot` in PostgreSQL schema `ledger` (`ledger.events`, `ledger.stream_heads`, `ledger.snapshots`, `ledger.consumer_*`). `JournalEntry` snapshots are written every 5 events (`snapshot every 5`), unencrypted because `ledger` carries no PII.
2. **Contract subscriptions:** Subscribes to both `transfers.integration.transfer_settled.v1` (backward-compatible legacy consumer) and `transfers.integration.transfer_settled.v2` (carries `external_settlement_ref`, `settlement_rail`, `settlement_batch_id`) on NATS JetStream via Watermill subscribers in `internal/component/ledger/infra/subscribers/`. Restores `TraceID` and `CausationID = MetaEventID` before dispatching commands onto `command.Bus`.
3. **Transfer uniqueness:** Because `entry_id` is deterministically derived from `transfer_id` (UUIDv5 over a fixed namespace), `stream_heads` OCC guarantees at-most-once posting per settled transfer across concurrent `v1`/`v2` deliveries.
4. **Read models:**
   - `ledger.account_balances` (inline `cqrspostgres.Projection`): keyed by `(account_id, currency)`, guarded against duplicate replay via `ledger.account_balance_entries(entry_id, event_type)` idempotency table inside the same write transaction.
   - `ledger.journal_entries` (async `consumer.TxProjection`): keyed by `entry_id`, starts from beginning (`WithStartFromBeginning()`).
   - `ledger.compliance_reviews` (async `consumer.TxProjection`): keyed by `entry_id`, tracks high-value settlement review status (`pending`, `approved`, `flagged`), `settlement_rail`, `settlement_batch_id`, and decision notes.
