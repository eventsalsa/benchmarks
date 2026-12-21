# Expense Approval and Payout Journey

1. Approval in `expenses` commits `ExpenseApproved` v2 and publishes `expenses.integration.expense_approved.v2` asynchronously via the outbound relay; `payouts` ingests the contract and reaches `PayoutExecuted` within 5 seconds in integration runs under healthy `BankPayoutGateway` responses.
2. Duplicate `ApproveExpense` calls by the same `Approver` and `RetryPayout` calls on an already `Queued` or `Executed` payout succeed idempotently with zero emitted events (`noop`).
3. If `BankPayoutGateway` deterministically declines a payout (`400`/`422`), `payouts` records `PayoutFailed` without altering the approved `expenses` record; a `FinanceOperator` triggers compensation forward via `RetryPayout`.
