# Expense Reimbursement Journey

1. Approval in `expenses` commits `ExpenseApproved` v2 atomically alongside the inline `expense_summaries` upsert and relays `expenses.integration.expense_approved.v2` asynchronously to `payouts` via Watermill (`v1` retained solely as a `deprecated` contract tombstone).
2. `payouts` converts each approved expense into a deterministic `payout-<expense_id>` aggregate, calls `BankPayoutGateway` with `Idempotency-Key: <payout_id>`, and reconciles asynchronous signed `BankWebhook` callbacks.
3. Permanent `400`/`422` bank refusals transition the payout to `FAILED` so `FinanceOps` can manually invoke `RetryPayout`; asynchronous `deferred` bank webhooks trigger `PayoutRecoveryPolicy` to automatically invoke `RetryPayout` within the 3-attempt cap.
4. Transient `5xx` or transport failures from `BankPayoutGateway` retry inside the `payouts` consumer daemon up to the configured retry budget before dead-lettering to the poison handler DLQ.
