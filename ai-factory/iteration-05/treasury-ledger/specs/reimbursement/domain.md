# Reimbursement Domain Rules

The `reimbursement` bounded context subscribes to approved expense contracts, initiates bank payout transfers through `BankPayoutGateway`, and tracks payout settlement or failure.

## Payout Request Rules

1. Each approved expense produces at most one reimbursement aggregate whose `reimbursement_id` equals the originating `expense_id`.
2. `RequestPayout` accepts `amount_cents` between `1` and `10_000_000` (inclusive); any other value is rejected with `ErrInvalidAmount`.
3. `RequestPayout` accepts only uppercase ISO-4217 currency codes `"USD"`, `"EUR"`, or `"GBP"`; any other value is rejected with `ErrInvalidCurrency`.
4. `RequestPayout` is idempotent: if the reimbursement already exists (in `requested`, `succeeded`, or `failed` status), it emits zero events (`noop`).

## Settlement and Failure Rules

5. `MarkPayoutSucceeded` requires an existing reimbursement; otherwise it is rejected with `ErrPayoutNotFound`.
6. `MarkPayoutSucceeded` requires `bank_reference` after trimming whitespace to be non-empty (`<= 120` bytes); otherwise it is rejected with `ErrEmptyBankReference`.
7. `MarkPayoutSucceeded` is idempotent: if the reimbursement is already `succeeded`, it emits zero events (`noop`).
8. `MarkPayoutSucceeded` on a `failed` reimbursement is rejected with `ErrPayoutAlreadyFailed`.
9. `MarkPayoutFailed` requires an existing reimbursement; otherwise it is rejected with `ErrPayoutNotFound`.
10. `MarkPayoutFailed` requires `failure_reason` after trimming whitespace to be non-empty (`<= 200` bytes); otherwise it is rejected with `ErrEmptyFailureReason`.
11. `MarkPayoutFailed` is idempotent: if the reimbursement is already `failed`, it emits zero events (`noop`).
12. `MarkPayoutFailed` on a `succeeded` reimbursement is rejected with `ErrPayoutAlreadySucceeded`.

## Gateway Integration and Read Freshness

13. `ExpenseApprovedPolicy` translates `expense.integration.expense_approved.v1` through the Inbound ACL into a `RequestPayout` command with causation restored from the originating `event_id` and `trace_id`.
14. `BankPayoutPolicy` invokes `BankPayoutGateway` with an idempotency key equal to `reimbursement_id`; HTTP `2xx` responses with a non-empty `bank_reference` of at most `120` bytes dispatch `MarkPayoutSucceeded`, HTTP `2xx` responses with a missing, unreadable, or `> 120`-byte `bank_reference` fail as non-retryable permanent faults, HTTP `4xx` responses (business declines) truncate `reason` on a UTF-8 rune boundary to at most `200` bytes and dispatch `MarkPayoutFailed`, and HTTP `5xx` or network errors are returned as retryable faults so the consumer retries up to `3` times before dead-lettering.
15. `reimbursement_summaries` updates synchronously inside the write transaction (`inline` delivery) and is read-consistent immediately after `RequestPayout`, `MarkPayoutSucceeded`, or `MarkPayoutFailed` commits.
