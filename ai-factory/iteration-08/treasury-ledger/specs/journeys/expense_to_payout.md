# Expense to Payout Journey

Cross-context saga connecting approved expenses in `expenses` to bank payout execution and settlement in `payouts`.

1. `expenses` publishes `expenses.integration.expense_approved.v2` asynchronously via `consumer.Reactor` after `ExpenseApproved` commits (`v1` is retained as a deprecated contract tombstone).
2. `payouts` consumes the contract through `ExpenseApproved Inbound ACL` and queues a deterministic payout (`payout-<expense_id>`), so duplicate deliveries converge to a single payout.
3. End-to-end delivery from expense approval to `payout_ledger` update is eventually consistent across the broker relay, `consumer.TxReactor` outbox forwarder, and async `consumer.TxProjection`.
4. When `BankPayoutGateway` returns `400` or `422`, `payouts` records `PayoutFailed` and `PayoutRetryPolicy` dispatches `RetryPayout` to transition the payout to `retrying` (up to 3 total retries).
