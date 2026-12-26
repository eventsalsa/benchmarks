# Fines Bounded Context

## Rules

1. A `Fine` tracks a monetary late fee associated with a single `loan_id` and `patron_id`, with statuses `unpaid`, `paid`, and `waived`.
2. `AssessLateFee` is triggered exclusively by `loans.integration.loan_late_fee_incurred.v1` via Inbound ACL and creates one `unpaid` fine per `loan_id` (enforced idempotently via a unique constraint on `loan_id`).
3. `PayFine` transitions an `unpaid` fine to `paid`; paying a paid or waived fine is rejected.
4. `WaiveFine` transitions an `unpaid` fine to `waived` with a non-empty reason; waiving a paid or waived fine is rejected.
5. No sensitive patron contact information (email, phone, address) is stored or published in the `fines` context.
6. The `patron_fines` read model is updated inline in the same transaction as every fine write and supports listing fines per patron and filtering by status.
