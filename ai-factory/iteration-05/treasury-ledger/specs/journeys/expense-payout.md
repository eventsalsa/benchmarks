# Expense-to-Payout Journey

1. Approval in `expense` commits synchronously with `expense.expense_summaries` and asynchronously publishes `expense.integration.expense_approved.v2` via an outbox-free `consumer.Reactor` relay; eventual delivery to `reimbursement` targets `< 5s` p99 in-process.
2. Duplicate deliveries of `expense.integration.expense_approved.v2` or repeated `ApproveExpense` calls are safe no-ops: `expense` emits zero duplicate `ExpenseApproved` events, and `reimbursement` keys streams by `expense_id` so `RequestPayout` emits zero duplicate `PayoutRequested` events.
3. Terminal bank declines (`4xx` from `BankPayoutGateway`) settle the reimbursement as `failed` (`PayoutFailed`) without reversing `expense` approval, preserving an auditable record for finance operations.
