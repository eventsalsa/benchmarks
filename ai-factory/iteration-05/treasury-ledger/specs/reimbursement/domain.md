# Reimbursement Domain Rules

The `reimbursement` bounded context subscribes to approved expense contracts, initiates bank payout transfers through `BankPayoutGateway`, and tracks payout settlement or failure.

## Payout Request Rules

1. Each approved expense produces at most one reimbursement aggregate whose `reimbursement_id` equals the originating `expense_id`.
2. `RequestPayout` accepts `amount_cents` between `1` and `10_000_000` (inclusive); any other value is rejected with `ErrInvalidAmount`.
3. `RequestPayout` accepts only uppercase ISO-4217 currency codes `"USD"`, `"EUR"`, or `"GBP"`; any other value is rejected with `ErrInvalidCurrency`.
4. `RequestPayout` requires `cost_center` after trimming whitespace to be between `1` and `64` bytes; otherwise it is rejected with `ErrInvalidCostCenter`.
5. `RequestPayout` is idempotent: if the reimbursement already exists (in `requested`, `succeeded`, or `failed` status), it emits zero events (`noop`).

## Settlement and Failure Rules

6. `MarkPayoutSucceeded` requires an existing reimbursement; otherwise it is rejected with `ErrPayoutNotFound`.
7. `MarkPayoutSucceeded` requires `bank_reference` after trimming whitespace to be non-empty (`<= 120` bytes); otherwise it is rejected with `ErrEmptyBankReference`.
8. `MarkPayoutSucceeded` is idempotent: if the reimbursement is already `succeeded`, it emits zero events (`noop`).
9. `MarkPayoutSucceeded` on a `failed` reimbursement is rejected with `ErrPayoutAlreadyFailed`.
10. `MarkPayoutFailed` requires an existing reimbursement; otherwise it is rejected with `ErrPayoutNotFound`.
11. `MarkPayoutFailed` requires `failure_reason` after trimming whitespace to be non-empty (`<= 200` bytes); otherwise it is rejected with `ErrEmptyFailureReason`.
12. `MarkPayoutFailed` is idempotent: if the reimbursement is already `failed`, it emits zero events (`noop`).
13. `MarkPayoutFailed` on a `succeeded` reimbursement is rejected with `ErrPayoutAlreadySucceeded`.

## Gateway Integration and Read Freshness

14. `ExpenseApprovedPolicy` translates `expense.integration.expense_approved.v2` through the Inbound ACL into a `RequestPayout` command (preserving mandatory `cost_center`) with causation restored from the originating `event_id` and `trace_id`. Historical `PayoutRequested` `v1` events upcast to `v2` with `cost_center: "UNASSIGNED"`.
15. `BankPayoutPolicy` invokes `BankPayoutGateway` with an idempotency key equal to `reimbursement_id`; HTTP `2xx` responses with a non-empty `bank_reference` of at most `120` bytes dispatch `MarkPayoutSucceeded`, HTTP `2xx` responses with a missing, unreadable, or `> 120`-byte `bank_reference` fail as non-retryable permanent faults, HTTP `4xx` responses (business declines) truncate `reason` on a UTF-8 rune boundary to at most `200` bytes and dispatch `MarkPayoutFailed`, and HTTP `5xx` or network errors are returned as retryable faults so the consumer retries up to `3` times before dead-lettering.
16. `reimbursement_summaries` updates synchronously inside the write transaction (`inline` delivery) and is read-consistent immediately after `RequestPayout`, `MarkPayoutSucceeded`, or `MarkPayoutFailed` commits.
