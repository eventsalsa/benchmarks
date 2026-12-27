# Fines Domain Rules

1. Every fine is identified by a unique `fine_id` (UUID), linked to one `loan_id`, `patron_id`, and `copy_id`, and begins in status `open`.
2. Late fees are assessed solely by `LateFeePolicy` when `loans.integration.copy_returned.v1` has `overdue_days > 0`.
3. Late fee calculation is `amount_cents = overdue_days * 100` (`$1.00 USD` per full overdue day), with `currency = "USD"`.
4. `AssessLateFee` is idempotent per `loan_id` so duplicate broker delivery never creates duplicate fines for the same loan.
5. `AssessLateFee` rejects requests with `overdue_days <= 0`, `amount_cents <= 0`, or `currency != "USD"` (`"invalid late fee"`).
6. `fines` maintains an authoritative per-patron running unpaid (`open`) fine balance (`total_unpaid_cents`), updated atomically in the same transaction as `LateFeeAssessed` (`+amount_cents`), `FinePaid` (`-amount_cents`, floored at `0`), and `FineWaived` (`-amount_cents`, floored at `0`).
7. Every newly committed `LateFeeAssessed` publishes `fines.integration.fine_assessed.v1` carrying `fine_id`, `loan_id`, `patron_id`, `amount_cents`, `total_unpaid_cents`, `currency`, and `assessed_at`. When `total_unpaid_cents >= 1000` (`$10.00 USD`), `patrons.UnpaidFinesSuspensionPolicy` automatically suspends the patron.
8. Valid fine statuses are `open`, `paid`, and `waived`.
9. `PayFine` transitions an `open` fine to `paid` (allowed for `Librarian` and `Manager`). `WaiveFine` transitions an `open` fine to `waived` with a required non-empty `reason` (**`Manager` only**; routine `Librarian` callers receive `403 forbidden`). Both reject missing or non-`open` fines.
10. Read queries expose patron fines via the `patron_fines` inline projection (`GET /v1/fines/{fine_id}`, `GET /v1/patrons/{patron_id}/fines`), supporting optional status filtering (`open`, `paid`, `waived`).
