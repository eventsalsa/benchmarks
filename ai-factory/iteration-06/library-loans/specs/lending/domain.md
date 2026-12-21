# Lending Domain Rules

The `lending` bounded context manages physical library catalog copies, single-copy patron loans, overdue late fee assessment, and async catalog/fee read models.

## Copy Registration

1. `RegisterCopy` requires non-empty `copy_id`, `title`, and `isbn`, plus a non-zero `registered_at` timestamp; missing fields are refused with `ErrInvalidCopyDetails`.
2. `RegisterCopy` succeeds only when no copy with `copy_id` exists yet; registering an existing `copy_id` is refused with `ErrCopyAlreadyRegistered`.
3. A registered copy starts in status `available` with no active loan and emits `CopyRegistered`.

## Checkout

4. `CheckoutCopy` requires non-empty `copy_id`, `loan_id`, and `patron_id`, plus non-zero `checked_out_at` and `due_at` timestamps; missing identifiers or zero timestamps are refused with `ErrInvalidCheckout`. `due_at` must be strictly after `checked_out_at` and must not exceed 30 days (`due_at.Sub(checked_out_at) <= 720h`); otherwise it is refused with `ErrInvalidLoanDuration`.
5. `CheckoutCopy` requires the copy to be registered; checking out an unknown copy is refused with `ErrCopyNotFound`.
6. `CheckoutCopy` succeeds when the copy status is `available`, or when the copy status is `reserved` and the caller's `patron_id` matches the head `ready` reservation; checking out a `checked_out` copy is refused with `ErrCopyAlreadyCheckedOut`, and checking out a copy `reserved` for another patron is refused with `ErrCopyReservedByOther`.
7. A successful `CheckoutCopy` transitions copy status to `checked_out`, marks any matching `ready` reservation held by that patron as `fulfilled`, records the active loan (`loan_id`, `patron_id`, `checked_out_at`, `due_at`), and emits `CopyCheckedOut`.

## Return & Late Fees

8. `ReturnCopy` requires non-empty `copy_id` and `loan_id`, plus a non-zero `returned_at` timestamp; missing `loan_id` is refused with `ErrInvalidLoanID`, and missing `copy_id` or zero `returned_at` is refused with `ErrInvalidReturn`.
9. `ReturnCopy` requires the copy to be registered; returning an unknown copy is refused with `ErrCopyNotFound`.
10. If `loan_id` has already been returned for that copy, `ReturnCopy` is accepted idempotently as a no-op with zero emitted events.
11. If `loan_id` is neither the active loan on the copy nor a previously returned loan on the copy, `ReturnCopy` is refused with `ErrLoanNotActive`.
12. If `returned_at` is strictly before the active loan's `checked_out_at`, `ReturnCopy` is refused with `ErrInvalidReturn`.
13. Overdue grace threshold is zero: a valid return where `returned_at <= due_at` (on-time) closes the active loan, marks `loan_id` returned, and emits `LoanReturned` with `overdue = false`. When no `waiting` reservation exists on the copy, copy status transitions to `available`. When one or more `waiting` reservations exist, the earliest reservation in FIFO order (`reserved_at`, then `reservation_id`) transitions from `waiting` to `ready` (`ready_at = returned_at`), copy status transitions to `reserved`, and `ReservationReady` is also emitted.
14. A valid return where `returned_at > due_at` (overdue) computes `days_overdue` as the ceiling of `(returned_at - due_at) / 24h` (minimum `1` day), assesses a late fee of `150` cents (`$1.50`) per overdue day (`amount_cents = days_overdue * 150`), closes the active loan, marks `loan_id` returned, and emits `LoanReturned` (`overdue = true`), followed by `LateFeeAssessed`, and—when a `waiting` reservation exists—transitions the head `waiting` reservation to `ready`, sets copy status to `reserved`, and emits `ReservationReady`.

## Reservations

15. `ReserveCopy` requires non-empty `copy_id`, `reservation_id`, and `patron_id`, plus a non-zero `reserved_at` timestamp; missing fields or zero timestamps are refused with `ErrInvalidReservation`.
16. `ReserveCopy` requires the copy to be registered; reserving an unknown copy is refused with `ErrCopyNotFound`.
17. If the same `reservation_id` already exists on the copy (in `waiting`, `ready`, `cancelled`, or `fulfilled` state) or the same `patron_id` already holds an active (`waiting` or `ready`) reservation on the copy, `ReserveCopy` is accepted idempotently as a no-op with zero emitted events.
18. If `patron_id` currently holds the copy's active loan, `ReserveCopy` is refused with `ErrPatronAlreadyHoldsLoan`.
19. A valid `ReserveCopy` appends a `waiting` reservation to the copy's FIFO queue (`queue_position` equals the 1-based count of `waiting` and `ready` reservations including the new entry) and emits `CopyReserved`.
20. `CancelReservation` requires non-empty `copy_id`, `reservation_id`, and `patron_id`, plus a non-zero `cancelled_at` timestamp; missing `reservation_id` is refused with `ErrInvalidReservationID`, and missing `copy_id`, `patron_id`, or zero `cancelled_at` is refused with `ErrInvalidReservation`.
21. `CancelReservation` requires the copy to be registered; cancelling on an unknown copy is refused with `ErrCopyNotFound`.
22. If `reservation_id` does not exist on the copy, `CancelReservation` is refused with `ErrReservationNotFound`.
23. If `reservation_id` belongs to a different `patron_id`, `CancelReservation` is refused with `ErrReservationNotOwned`.
24. If `reservation_id` is already `cancelled` (or `fulfilled`), `CancelReservation` is accepted idempotently as a no-op with zero emitted events.
25. A valid `CancelReservation` marks the reservation `cancelled` (`cancelled_at = cmd.cancelled_at`) and emits `ReservationCancelled`. If the cancelled reservation was `ready`, copy status transitions to `available` (remaining `waiting` reservations stay queued in FIFO order for the next `LoanReturned`). If the cancelled reservation was `waiting`, copy status is unchanged.

## Read Models & Freshness

26. `catalog_views` tracks each copy's current title, ISBN, status (`available`, `checked_out`, or `reserved`), active loan ID, active patron ID, due timestamp, and last returned timestamp, updated asynchronously from outbox-relayed integration events (`CopyRegistered`, `CopyCheckedOut`, `LoanReturned`, `ReservationReady`, and `ReservationCancelled` when releasing a `ready` hold; eventual consistency target under 2 seconds).
27. `late_fees` tracks each assessed overdue fee keyed by `loan_id` with `copy_id`, `patron_id`, `days_overdue`, `amount_cents`, and `assessed_at`, updated asynchronously from `lending.integration.late_fee_assessed.v1` (eventual consistency target under 2 seconds).
28. `reservations_view` tracks each reservation keyed by `reservation_id` with `copy_id`, `patron_id`, `status` (`waiting`, `ready`, or `cancelled`), `queue_position`, `reserved_at`, `ready_at`, and `cancelled_at`, updated asynchronously from outbox-relayed integration events (eventual consistency target under 2 seconds).
