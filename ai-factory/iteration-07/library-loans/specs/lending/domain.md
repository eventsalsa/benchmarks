# Lending Bounded Context

The `lending` bounded context manages physical library copy registration, patron checkouts, returns, conditional late-fee assessment, and patron late-fee totals.

## Business Rules

### Copy Registration (`RegisterCopy`)

1. `copy_id` must be a valid non-empty UUID.
2. `isbn` must contain either 10 or 13 digits after removing hyphens and spaces.
3. `title` must be non-empty after trimming whitespace.
4. Registering an unregistered copy emits `CopyRegistered` and records the copy as available in `copy_catalog`.
5. Re-registering an existing copy with the exact same normalized `isbn` and trimmed `title` is an idempotent no-op that emits zero events.
6. Re-registering an existing copy with a different normalized `isbn` or trimmed `title` is rejected as a conflict.

### Copy Checkout (`CheckoutCopy`)

7. `copy_id`, `loan_id`, and `patron_id` must be valid non-empty UUIDs.
8. `loan_days` must be between 1 and 30 inclusive.
9. Checking out an unregistered copy is rejected as not found.
10. Checking out an available copy emits `CopyCheckedOut` with `due_at = checked_out_at + loan_days * 24h` and updates `copy_catalog` to checked out.
11. Checking out a copy that is already checked out under the exact same `loan_id` and `patron_id` is an idempotent no-op that emits zero events.
12. Checking out a copy that is already checked out under a different `loan_id` or `patron_id` is rejected as already checked out.

### Loan Return (`ReturnCopy`)

13. `copy_id`, `loan_id`, and `patron_id` must be valid non-empty UUIDs.
14. Returning an unregistered copy is rejected as not found.
15. Returning an available copy whose `last_loan_id` equals the supplied `loan_id` and whose `last_borrower_id` equals the supplied `patron_id` is an idempotent no-op that emits zero events.
16. Returning an available copy without a matching `last_loan_id` and `last_borrower_id` is rejected as not checked out.
17. Returning a checked-out copy with a mismatched `loan_id` or `patron_id` is rejected as wrong borrower or loan.
18. Returning a checked-out copy on or before `due_at` (`returned_at <= due_at`) emits `LoanReturned` with `late_days = 0`, marks the copy available in `copy_catalog`, and publishes `lending.integration.loan_returned.v1`.
19. Returning a checked-out copy after `due_at` (`returned_at > due_at`) emits `LoanReturned` with `late_days = ceil((returned_at - due_at) / 24h)` (minimum 1 day) and `LateReturnRecorded`, marks the copy available in `copy_catalog`, and publishes `lending.integration.loan_returned.v1` and `lending.integration.late_return_recorded.v1`.

### Late-Fee Policy & Assessment (`LateFeePolicy`, `AssessLateFee`)

20. `LateFeePolicy` inspects `lending.integration.late_return_recorded.v1`: when `late_days <= 0`, it emits zero commands.
21. When `late_days > 0`, `LateFeePolicy` computes `fee_cents = min(late_days * 50, 2500)` and dispatches `AssessLateFee` for `PatronAccount`.
22. `AssessLateFee` requires valid non-empty UUIDs for `patron_id`, `loan_id`, and `copy_id`, `late_days >= 1`, and `fee_cents` between 1 and 2500 inclusive.
23. Assessing a late fee for a `loan_id` that has not yet been assessed on that `PatronAccount` emits `LateFeeAssessed` and increments the patron's total balance.
24. Re-assessing a `loan_id` already recorded on that `PatronAccount` is an idempotent no-op that emits zero events.

### Read Models & Freshness SLAs

25. `copy_catalog` is updated synchronously inline in the same database transaction as `Copy` state writes (strong read-after-write consistency).
26. `patron_late_fees` is updated asynchronously via the transactional SQL outbox and Watermill consumer after `LateFeeAssessed` commits (eventual consistency, target freshness under 2 seconds in normal operation).
