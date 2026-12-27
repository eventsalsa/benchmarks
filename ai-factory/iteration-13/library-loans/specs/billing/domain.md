# Billing Bounded Context

1. The `billing` context owns late-fee `Fine` records and exposes patron fine read models (`patron_fines`).
2. `LateFeePolicy` subscribes to `lending.integration.loan_returned.v1` and dispatches `AssessLateFee` strictly when `overdue_days > 0` (regardless of whether `condition` is `intact` or `damaged`).
3. Late fee schedule: `amount_cents = overdue_days * 150` (`$1.50` per overdue day), `currency = "USD"`, initial status `unpaid`.
4. `AssessLateFee` is idempotent per `loan_id` via a unique constraint on `billing.fines(loan_id)` so duplicate redelivery of `loan_returned.v1` produces a single fine (no-op on duplicate).
5. `PayFine` transitions an `unpaid` fine to `paid`; paying an already `paid` or `waived` fine is rejected.
6. `WaiveFine` transitions an `unpaid` fine to `waived` with a non-empty `reason`; waiving an already `paid` or `waived` fine is rejected.
7. `billing` stores zero patron contact PII; `patron_fines` serves `librarian`, `auditor`, and owning `patron` queries (< 200ms p95).
