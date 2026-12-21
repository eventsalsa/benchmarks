# Lending Domain Rules

The `lending` bounded context manages physical library catalog copies, single-copy patron loans, overdue late fee assessment, and async catalog/fee read models.

## Copy Registration

1. `RegisterCopy` requires non-empty `copy_id`, `title`, and `isbn`, plus a non-zero `registered_at` timestamp; missing fields are refused with `ErrInvalidCopyDetails`.
2. `RegisterCopy` succeeds only when no copy with `copy_id` exists yet; registering an existing `copy_id` is refused with `ErrCopyAlreadyRegistered`.
3. A registered copy starts in status `available` with no active loan and emits `CopyRegistered`.

## Checkout

4. `CheckoutCopy` requires non-empty `copy_id`, `loan_id`, and `patron_id`, plus non-zero `checked_out_at` and `due_at` timestamps; missing identifiers or zero timestamps are refused with `ErrInvalidCheckout`. `due_at` must be strictly after `checked_out_at` and must not exceed 30 days (`due_at.Sub(checked_out_at) <= 720h`); otherwise it is refused with `ErrInvalidLoanDuration`.
5. `CheckoutCopy` requires the copy to be registered; checking out an unknown copy is refused with `ErrCopyNotFound`.
6. `CheckoutCopy` succeeds only when the copy status is `available`; checking out an already checked-out copy is refused with `ErrCopyAlreadyCheckedOut`.
7. A successful `CheckoutCopy` transitions copy status to `checked_out`, records the active loan (`loan_id`, `patron_id`, `checked_out_at`, `due_at`), and emits `CopyCheckedOut`.

## Return & Late Fees

8. `ReturnCopy` requires non-empty `copy_id` and `loan_id`, plus a non-zero `returned_at` timestamp; missing `loan_id` is refused with `ErrInvalidLoanID`, and missing `copy_id` or zero `returned_at` is refused with `ErrInvalidReturn`.
9. `ReturnCopy` requires the copy to be registered; returning an unknown copy is refused with `ErrCopyNotFound`.
10. If `loan_id` has already been returned for that copy, `ReturnCopy` is accepted idempotently as a no-op with zero emitted events.
11. If `loan_id` is neither the active loan on the copy nor a previously returned loan on the copy, `ReturnCopy` is refused with `ErrLoanNotActive`.
12. If `returned_at` is strictly before the active loan's `checked_out_at`, `ReturnCopy` is refused with `ErrInvalidReturn`.
13. Overdue grace threshold is zero: a valid return where `returned_at <= due_at` (on-time) transitions copy status to `available`, clears the active loan, marks `loan_id` returned, and emits only `LoanReturned` with `overdue = false`.
14. A valid return where `returned_at > due_at` (overdue) computes `days_overdue` as the ceiling of `(returned_at - due_at) / 24h` (minimum `1` day), assesses a late fee of `150` cents (`$1.50`) per overdue day (`amount_cents = days_overdue * 150`), transitions copy status to `available`, marks `loan_id` returned, and emits `LoanReturned` (`overdue = true`) followed by `LateFeeAssessed`.

## Read Models & Freshness

15. `catalog_views` tracks each copy's current title, ISBN, status (`available` or `checked_out`), active loan ID, active patron ID, due timestamp, and last returned timestamp, updated asynchronously from outbox-relayed integration events (eventual consistency target under 2 seconds).
16. `late_fees` tracks each assessed overdue fee keyed by `loan_id` with `copy_id`, `patron_id`, `days_overdue`, `amount_cents`, and `assessed_at`, updated asynchronously from `lending.integration.late_fee_assessed.v1` (eventual consistency target under 2 seconds).
