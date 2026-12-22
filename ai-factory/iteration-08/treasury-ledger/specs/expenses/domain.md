# Expenses Domain Rules

The `expenses` bounded context owns employee expense submission, receipt attachment, and manager approval or rejection prior to payout.

1. `SubmitExpense` requires non-blank `expense_id`, `submitter_id`, and `description`, plus `amount_cents` strictly greater than `0` and at most `50000000` ($500,000.00).
2. `SubmitExpense` is idempotent: re-submitting an existing expense with identical `submitter_id`, `amount_cents`, and `description` emits zero events (`noop`); re-submitting with different fields is rejected with `ErrExpenseAlreadyExists`.
3. `AttachReceipt` requires an existing expense in `submitted` status and non-blank `receipt_id` and `storage_uri`. Attaching to an approved or rejected expense is rejected with `ErrExpenseFinalized`.
4. `AttachReceipt` is idempotent: re-attaching a `receipt_id` already present on the expense emits zero events (`noop`).
5. `ApproveExpense` requires an existing expense in `submitted` status and a non-blank `approver_id`. If `approver_id` equals `submitter_id`, the command is rejected with `ErrSelfApprovalForbidden`.
6. `ApproveExpense` requires at least one attached receipt when `amount_cents` is strictly greater than `10000` ($100.00); otherwise it is rejected with `ErrReceiptRequired`.
7. `ApproveExpense` is idempotent: approving an already-approved expense with the same `approver_id` emits zero events (`noop`). Approving a rejected expense or an approved expense with a different `approver_id` is rejected with `ErrExpenseFinalized`.
8. `RejectExpense` requires an existing expense in `submitted` status, a non-blank `approver_id`, and a non-blank `reason`. If `approver_id` equals `submitter_id`, the command is rejected with `ErrSelfApprovalForbidden`.
9. `RejectExpense` is idempotent: rejecting an already-rejected expense with the same `approver_id` and `reason` emits zero events (`noop`). Rejecting an approved expense or a rejected expense with a different `approver_id` or `reason` is rejected with `ErrExpenseFinalized`.
10. The `Expense` aggregate writes a snapshot every 5 committed events.
11. The inline `expense_summaries` projection updates in the same PostgreSQL transaction as committed `Expense` events, guaranteeing immediate read-your-writes consistency.
12. `ExpenseApproved` publishes the immutable contract `expenses.integration.expense_approved.v2` through the `ExpenseApproved Outbound ACL` relay. Contract `expenses.integration.expense_approved.v1` is retained solely as a deprecated tombstone.
13. `ExpenseApproved` v2 adds `currency` (defaulting blank to `"USD"`) and `cost_center` (defaulting blank to `"GENERAL"`). Historical `ExpenseApproved` v1 events remain immutable and upcast to v2 on decode with those defaults.
