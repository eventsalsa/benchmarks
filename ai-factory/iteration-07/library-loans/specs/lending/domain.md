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
26. `patron_late_fees` (including per-loan fee ledger entries and latest fee fields) is updated asynchronously via the transactional SQL outbox and Watermill consumer after `LateFeeAssessed` commits (eventual consistency, target freshness under 2 seconds in normal operation).
27. `reservation_queue` is updated synchronously inline in the same database transaction as `ReservationQueue` state writes (strong read-after-write consistency).

### Timestamps

28. All command timestamps (`registered_at`, `checked_out_at`, `returned_at`, `placed_at`, `cancelled_at`, `checked_at`, `claimed_at`) must be valid RFC3339 or RFC3339Nano timestamps; invalid timestamps are rejected as invalid input.

### Reservation Queue (`ReserveCopy`, `CancelReservation`, `OfferNextReservation`, `ClaimReservation`)

29. `ReserveCopy` requires valid non-empty UUIDs for `copy_id`, `reservation_id`, and `patron_id` plus a valid `placed_at` timestamp.
30. Re-submitting `ReserveCopy` with an existing `reservation_id`, the same `patron_id`, and status `queued` or `ready` is an idempotent no-op that emits zero events.
31. Re-submitting `ReserveCopy` with an existing `reservation_id` whose `patron_id` differs or whose status is `cancelled` or `claimed` is rejected as a reservation conflict.
32. Placing a reservation for a `patron_id` that already holds another active (`queued` or `ready`) reservation on the same `copy_id` is rejected.
33. Placing a valid new reservation appends it to the FIFO queue with 1-based `position`, emits `ReservationPlaced`, and updates `reservation_queue` inline.
34. `CancelReservation` requires valid non-empty UUIDs for `copy_id`, `reservation_id`, and `patron_id` plus a valid `cancelled_at` timestamp; missing reservations are rejected as not found, mismatched patrons are rejected as wrong reservation patron, and `claimed` reservations are rejected as already claimed.
35. Cancelling an already `cancelled` reservation with the matching `patron_id` is an idempotent no-op that emits zero events; cancelling a `queued` or `ready` reservation emits `ReservationCancelled`.
36. `ReservationPolicy` consumes `lending.integration.loan_returned.v1` and dispatches `OfferNextReservation` for `ReservationQueue`.
37. `OfferNextReservation` promotes the earliest `queued` entry (if no entry is currently `ready`) to `ready` and emits `ReservationReady`; if an entry is already `ready` it is an idempotent no-op; if no `queued` entry exists it emits `ReservationQueueEmpty`.
38. During `CheckoutCopy`, if a `ready` reservation exists in the same-transaction `reservation_queue` lookup table for `copy_id`, checkout is rejected unless the supplied `reservation_id` and `patron_id` match that `ready` reservation; supplying an invalid non-empty `reservation_id` is rejected as invalid input.
39. When `CheckoutCopy` succeeds with a matching `reservation_id`, it emits both `CopyCheckedOut` and `ReservationClaimRequested`, publishing `lending.integration.reservation_claim_requested.v1`.
40. `ReservationClaimPolicy` consumes `lending.integration.reservation_claim_requested.v1` and dispatches `ClaimReservation` for `ReservationQueue`.
41. `ClaimReservation` transitions a matching `ready` reservation to `claimed` with `loan_id` and emits `ReservationClaimed`; repeating the claim with the same `loan_id` and `patron_id` on an already `claimed` reservation is an idempotent no-op; missing, non-ready, or mismatched reservations are rejected.
