# Lending Domain

The lending bounded context tracks library copies, their loans, and late fees assessed when a loan is returned after its due date. Aggregate state, conventions, and business rules below are authoritative.

## Copy Registration Rules

1. `RegisterCopy` requires a non-empty ISBN; an empty or whitespace-only ISBN is rejected with `ErrInvalidISBN`.
2. `RegisterCopy` requires a non-empty title; an empty or whitespace-only title is rejected with `ErrInvalidTitle`.
3. `RegisterCopy` requires `daily_late_fee_cents >= 0`; negative values are rejected with `ErrNegativeDailyLateFee`.
4. `RegisterCopy` requires `max_loan_days > 0`; zero or negative values are rejected with `ErrInvalidMaxLoanDays`.
5. Validation rules (1-4) are evaluated before existence checks; when a copy is already registered with conflicting `(isbn, title, daily_late_fee_cents, max_loan_days)`, `RegisterCopy` is rejected with `ErrCopyAlreadyExists`.
6. When a copy is already registered with identical `(isbn, title, daily_late_fee_cents, max_loan_days)`, `RegisterCopy` is an idempotent no-op that emits zero events.
7. A newly registered copy emits `CopyRegistered` v1 and has status `available`.

## Checkout Rules

8. `CheckoutCopy` rejects a copy that has not been registered with `ErrCopyNotFound`.
9. When a copy is already `checked_out` with the same `checkout_ref` and the same `patron_id`, `CheckoutCopy` is an idempotent no-op that emits zero events.
10. When a copy is already `checked_out` with a different `checkout_ref` or a different `patron_id`, `CheckoutCopy` is rejected with `ErrCopyUnavailable`.
11. A successful `CheckoutCopy` sets status `checked_out`, records `borrower_patron_id` and `checkout_ref`, and sets `due_at = checked_out_at + max_loan_days * 24h`.
12. A successful `CheckoutCopy` emits `CopyCheckedOut` v1.

## Return Rules

13. `ReturnCopy` rejects a copy that has not been registered with `ErrCopyNotFound`.
14. When a copy is already `available` and its `last_return_ref` equals the requested `return_ref`, `ReturnCopy` is an idempotent no-op that emits zero events.
15. When a copy is not currently `checked_out` and the requested `return_ref` does not match `last_return_ref`, `ReturnCopy` is rejected with `ErrCopyNotCheckedOut`.
16. When a copy is `checked_out` to a patron other than the requesting patron, `ReturnCopy` is rejected with `ErrNotBorrower`.
17. When `returned_at` is at or before `due_at`, `ReturnCopy` emits `LoanReturnedOnTime` v1, clears the loan fields, sets status `available`, and records `last_return_ref`.
18. When `returned_at` is after `due_at`, days late is `ceil((returned_at - due_at) / 24h)` with a minimum of 1, and `fee_cents = days_late * daily_late_fee_cents`.
19. When `returned_at` is after `due_at`, `ReturnCopy` emits `LoanReturnedLate` v1 carrying `days_late` and `fee_cents`, clears the loan fields, sets status `available`, and records `last_return_ref`.

## Late Fee Rules

20. `AssessLateFee` requires `days_late > 0`; non-positive values are rejected with `ErrInvalidDaysLate`.
21. `AssessLateFee` requires `amount_cents >= 0`; negative values are rejected with `ErrInvalidLateFeeAmount`.
22. Validation rules (20-21) are evaluated before existence checks; when a fee with the same `fee_id` already exists, `AssessLateFee` is an idempotent no-op that emits zero events.
23. `AssessLateFee` emits `LateFeeAssessed` v1 and records the fee in the late-fee ledger.
24. `LateFeePolicy` derives `fee_id` deterministically as a UUID v5 over `copy_id:return_ref`, translates a `LoanReturnedLate` notice into `AssessLateFee`, and maps the notice's `fee_cents` to `amount_cents`.

## Reservation Rules

25. `ReserveCopy` rejects a copy that has not been registered with `ErrCopyNotFound`.
26. When the requested `reservation_id` is already queued or equals the copy's `ready_reservation_id`, `ReserveCopy` is an idempotent no-op that emits zero events.
27. `ReserveCopy` rejects an `available` copy that has no ready hold with `ErrCopyAvailableForCheckout`.
28. `ReserveCopy` rejects a patron who already has a queued reservation or holds the ready reservation on the copy with `ErrReservationAlreadyActive`.
29. A successful `ReserveCopy` emits `CopyReserved` v1 with `queue_position = len(existing queue) + 1`, appends the reservation to the queue, and leaves the copy's circulation status unchanged.
30. `CancelReservation` rejects a copy that has not been registered with `ErrCopyNotFound`.
31. When the requested `reservation_id` is already recorded in the copy's cancelled reservation IDs, `CancelReservation` is an idempotent no-op that emits zero events.
32. `CancelReservation` rejects a reservation that is neither queued nor the ready reservation with `ErrReservationNotFound`.
33. `CancelReservation` rejects cancellation by a patron other than the reservation owner with `ErrNotReservationOwner`.
34. A successful `CancelReservation` emits `ReservationCancelled` v1, removes a queued reservation from the queue, records the reservation ID in the copy's cancelled reservation IDs, and when the cancelled reservation was the ready hold clears the ready hold and sets copy status `available`; remaining queued reservations stay queued and promotion happens only on a later return.

## Reservation Return and Claim Rules

35. When a checked-out copy is returned and its reservation queue is non-empty, `ReturnCopy` emits `ReservationReady` v1 for the head reservation immediately after `LoanReturnedOnTime` or `LoanReturnedLate`, with `ready_at = returned_at`, pops the head reservation, records it as `ready_reservation_id` with its patron as `ready_patron_id`, and sets copy status `reserved`.
36. When a copy is `reserved` and `CheckoutCopy` is requested by a patron other than `ready_patron_id`, it is rejected with `ErrCopyReservedForAnotherPatron`.
37. When a copy is `reserved` and `CheckoutCopy` is requested by `ready_patron_id`, it emits `ReservationClaimed` v1 followed by `CopyCheckedOut` v1, clears the ready hold, and transitions the copy to `checked_out`.
