# Fines Domain

1. A `Fine` tracks an overdue fee owed by a patron for a specific `loan_id`, with status in `{outstanding, paid}`.
2. `LateFeePolicy` triggers `AssessLateFee` only when `lending.integration.copy_returned.v1` reports `overdue_days > 0`.
3. `amount_cents` equals `overdue_days * 100` (USD `$1.00` per overdue day).
4. `AssessLateFee` is idempotent per `loan_id` via a unique constraint on `loan_id`: redelivering the same return event does not create duplicate fines.
5. `AssessLateFee` rejects `overdue_days <= 0`.
6. `PayFine` requires an `outstanding` fine and transitions it to `paid`; paying an already-paid fine is rejected.
7. `patron_fines` updates inline within each write transaction and supports listing fines by `patron_id` (eventual consistency target: `< 2s` after copy return via NATS JetStream).
8. On `LateFeeAssessed`, `fines` publishes `fines.integration.late_fee_assessed.v1` (opaque IDs, `overdue_days`, and `amount_cents`; zero patron PII) via the transactional SQL outbox so `patrons` can evaluate automatic fine-threshold suspension asynchronously.
