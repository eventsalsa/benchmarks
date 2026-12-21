# Expenses Domain Rules

The `expenses` bounded context owns employee reimbursement submissions, receipt attachments, and manager approval or rejection decisions prior to payout execution.

## Submission & Receipts

1. `SubmitExpense` requires a non-empty `expense_id`, a non-empty `submitter_id`, a non-empty `title`, a positive `amount_cents` (`> 0`), and a valid 3-letter uppercase ISO currency code (e.g. `USD`, `EUR`); otherwise it is rejected with invalid expense error.
2. Submitting an `expense_id` that already exists with identical `submitter_id`, `title`, `amount_cents`, and `currency` is an idempotent no-op emitting zero events; submitting an existing `expense_id` with any differing attribute is rejected as already existing.
3. `AttachReceipt` requires an existing expense in `SUBMITTED` status and non-empty `receipt_id` and `storage_key`; missing expenses, invalid receipts, or expenses already `APPROVED` or `REJECTED` are rejected.
4. Attaching a `receipt_id` already present on a `SUBMITTED` expense with the same `storage_key` is an idempotent no-op emitting zero events; attaching the same `receipt_id` with a different `storage_key` is rejected as invalid receipt.
5. `Expense` aggregates emit snapshot checkpoints every 5 committed events (`snapshot every 5`).

## Approval & Rejection

6. `ApproveExpense` requires an existing expense and a non-empty `approver_id`, and accepts an optional `cost_center` (blank defaults to `"GENERAL"`). If `approver_id == submitter_id`, the command is rejected for self-approval protection.
7. Approving an already `APPROVED` expense with the same `approver_id` is an idempotent no-op emitting zero events; approving an expense already `APPROVED` by a different approver or already `REJECTED` is rejected as already decided.
8. `ExpenseApproved` v2 upcasts historical v1 events, defaulting blank `currency` to `"USD"` and blank `cost_center` to `"GENERAL"`.
9. `RejectExpense` requires an existing expense, a non-empty `approver_id`, and a non-empty `reason`. If `approver_id == submitter_id`, the command is rejected for self-approval protection.
10. Rejecting an already `REJECTED` expense with the same `approver_id` and `reason` is an idempotent no-op emitting zero events; rejecting an expense already `APPROVED` or already `REJECTED` with different actor or reason is rejected as already decided.

## Read Model & Integration SLA

11. `expense_summaries` updates inline inside the same PostgreSQL write transaction as the committed `Expense` events (including `cost_center` on approval), guaranteeing immediate read-your-writes consistency.
12. `ExpenseApproved` publishes immutable contract `expenses.integration.expense_approved.v2` asynchronously via an Event-Sourced `consumer.Reactor` relay onto topic `expenses.integration.expense_approved.v2` (at-least-once delivery). Contract `expenses.integration.expense_approved.v1` is retained solely as a `deprecated` tombstone.
