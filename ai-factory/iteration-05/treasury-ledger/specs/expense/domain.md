# Expense Domain Rules

The `expense` bounded context owns corporate expense submission, receipt line accumulation, finance approval or rejection, and publication of approved expense integration facts.

## Submission Rules

1. `SubmitExpense` accepts positive `total_cents` between `1` and `10_000_000` (inclusive); any other value is rejected with `ErrInvalidAmount`.
2. `SubmitExpense` accepts only uppercase ISO-4217 currency codes `"USD"`, `"EUR"`, or `"GBP"`; any other value is rejected with `ErrInvalidCurrency`.
3. `SubmitExpense` requires `description` after trimming whitespace to be between `1` and `200` bytes; otherwise it is rejected with `ErrEmptyDescription`.
4. `SubmitExpense` is idempotent: if the expense already exists in any state with the same `employee_id`, `currency`, initial submitted `total_cents`, and trimmed `description`, it emits zero events (`noop`). If an expense already exists with different initial attributes, it is rejected with `ErrExpenseAlreadyExists`.

## Receipt Line Rules

5. `AddReceiptLine` requires an existing expense; otherwise it is rejected with `ErrExpenseNotFound`.
6. `AddReceiptLine` requires the expense status to be `pending`; if it is `approved` or `rejected`, it is rejected with `ErrExpenseNotPending`.
7. `AddReceiptLine` requires `employee_id` to match the expense owner; otherwise it is rejected with `ErrWrongEmployee`.
8. `AddReceiptLine` requires `amount_cents` between `1` and `10_000_000` (inclusive); otherwise it is rejected with `ErrInvalidAmount`.
9. `AddReceiptLine` requires `merchant` after trimming whitespace to be between `1` and `120` bytes; otherwise it is rejected with `ErrEmptyMerchant`.
10. `AddReceiptLine` is idempotent per `line_id`: if `line_id` was already added with matching trimmed `merchant` and `amount_cents`, it emits zero events (`noop`); if `line_id` already exists with different `merchant` or `amount_cents`, it is rejected with `ErrDuplicateLineConflict`.
11. `AddReceiptLine` rejects additions where `total_cents + amount_cents > 10_000_000` with `ErrTotalExceedsLimit`.

## Approval and Rejection Rules

12. `ApproveExpense` requires an existing expense; otherwise it is rejected with `ErrExpenseNotFound`.
13. `ApproveExpense` forbids self-approval: if `approver_id == employee_id`, it is rejected with `ErrSelfApprovalForbidden`.
14. `ApproveExpense` requires `cost_center` after trimming whitespace to be between `1` and `64` bytes; otherwise it is rejected with `ErrInvalidCostCenter`.
15. `ApproveExpense` is idempotent: if the expense is already `approved`, it emits zero events (`noop`).
16. `ApproveExpense` on a `rejected` expense is rejected with `ErrExpenseAlreadyRejected`.
17. `RejectExpense` requires an existing expense; otherwise it is rejected with `ErrExpenseNotFound`.
18. `RejectExpense` forbids self-rejection: if `approver_id == employee_id`, it is rejected with `ErrSelfRejectionForbidden`.
19. `RejectExpense` requires `reason` after trimming whitespace to be between `1` and `200` bytes; otherwise it is rejected with `ErrEmptyReason`.
20. `RejectExpense` is idempotent: if the expense is already `rejected`, it emits zero events (`noop`).
21. `RejectExpense` on an `approved` expense is rejected with `ErrExpenseAlreadyApproved`.

## Snapshots and Read Freshness

22. `Expense` emits snapshots every `5` committed events at `SchemaVersion: 2`; loading a `SchemaVersion: 1` snapshot upcasts it by assigning `cost_center: "UNASSIGNED"` when status is `approved` so replay loads at most 4 trailing events after the latest snapshot.
23. `expense_summaries` updates synchronously inside the write transaction (`inline` delivery) and is read-consistent immediately after `SubmitExpense`, `AddReceiptLine`, `ApproveExpense`, or `RejectExpense` returns.
24. Each `ExpenseApproved` `v2` event carries the complete snapshot needed to publish `expense.integration.expense_approved.v2` (`expense_id`, `employee_id`, `approver_id`, `currency`, `total_cents`, `cost_center`, `approved_at`) without reading `expense_summaries`; historical `ExpenseApproved` `v1` events upcast to `v2` with `cost_center: "UNASSIGNED"`.
