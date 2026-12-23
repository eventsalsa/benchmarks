# Lending Domain Specification

The `lending` bounded context owns patron records with encrypted contact information, physical copy inventory, loans, return processing, late fees, return audit entries, and the outbound integration contracts derived from loan returns and late fees.

## Patrons and confidential contact information

1. A patron is identified by a unique `patron_id` UUID and records `full_name`, contact `email`, contact `phone`, `registered_at`, `contact_erased`, `suspended`, and `suspended_at`.
2. A full name is valid when it is non-empty after trimming leading and trailing whitespace. An email is valid when its trimmed form contains exactly one `@` with a non-empty local part and a non-empty domain part. A phone is valid when its trimmed form contains only ASCII digits, spaces, `+`, `-`, `(`, and `)`, and contains at least 7 ASCII digits after ignoring spaces, `+`, `-`, `(`, and `)`.
3. `RegisterPatron` requires a new `patron_id`, valid `full_name`, valid `email`, and valid `phone`. It rejects an already-registered patron with `ErrPatronAlreadyRegistered`, an empty full name with `ErrInvalidFullName`, an invalid email with `ErrInvalidEmail`, and an invalid phone with `ErrInvalidPhone`.
4. A successful `RegisterPatron` sets `contact_erased = false` and emits `PatronRegistered` carrying `patron_id`, `full_name`, `email`, `phone`, and `registered_at`.
5. `UpdatePatronContact` replaces `email` and `phone`. It rejects an unknown patron with `ErrPatronNotFound`, an erased contact record with `ErrPatronContactErased`, an invalid email with `ErrInvalidEmail`, and an invalid phone with `ErrInvalidPhone`.
6. A successful `UpdatePatronContact` emits `PatronContactUpdated` carrying `patron_id`, `email`, `phone`, and `updated_at`.
7. `ErasePatronContact` rejects an unknown patron with `ErrPatronNotFound`. On the first successful erasure it sets `contact_erased = true` and emits `PatronContactErased` carrying `patron_id` and `erased_at`. Repeating `ErasePatronContact` for an already-erased patron succeeds as an idempotent no-op and emits no event.
8. Patron `email` and `phone` are confidential contact data. They are encrypted at rest under the patron-scoped erasable encryption key and are decrypted only for authorized patron reads. Return audit entries, outbox rows, and published integration contracts never contain patron `email`, `phone`, or `full_name`.
9. After erasure, patron reads succeed with `contact_erased = true` and empty `email` and `phone` values, and `UpdatePatronContact` continues to reject with `ErrPatronContactErased`.
10. Exact-match patron lookup by email uses a keyed blind index computed from the trimmed, lowercased email. Erased and empty email values have no blind-index value and cannot be matched.

## Copies

11. A physical copy is identified by a unique `copy_id` UUID and records `title`, optional `isbn`, `status`, and `added_at`. Its status is one of `available`, `on_loan`, or `quarantined`.
12. `AddCopy` creates a copy in `available` status and emits `CopyAdded` carrying `copy_id`, `title`, `isbn`, and `added_at`. It rejects an existing `copy_id` with `ErrCopyAlreadyExists` and a title that is empty after trimming with `ErrInvalidCopyTitle`.
13. `MarkCopyOnLoan` transitions a copy from `available` to `on_loan` and emits `CopyMarkedOnLoan` carrying `copy_id`, `loan_id`, and `marked_at`. It rejects an unknown copy with `ErrCopyNotFound`, is an idempotent no-op when the copy is already `on_loan` (including when the command carries a different loan ID), is an idempotent no-op when the loan has already been returned so a late checkout policy cannot reopen a returned copy, and rejects a `quarantined` copy with `ErrCopyQuarantined`.
14. `RestockCopy` transitions a copy from `on_loan` to `available` and emits `CopyRestocked` carrying `copy_id`, `loan_id`, and `restocked_at`. It rejects an unknown copy with `ErrCopyNotFound`, is an idempotent no-op when the copy is already `available` or when the copy is on a different active loan, and rejects a `quarantined` copy with `ErrCopyQuarantined`.
15. `QuarantineCopy` transitions a copy from `on_loan` to `quarantined` and emits `CopyQuarantined` carrying `copy_id`, `loan_id`, and `quarantined_at`. It rejects an unknown copy with `ErrCopyNotFound`, is an idempotent no-op when the copy is already `quarantined` or when the copy is on a different active loan, and rejects an `available` copy with `ErrCopyNotOnLoan`.

## Loans and returns

16. A loan is identified by a unique `loan_id` UUID and records `copy_id`, `patron_id`, `checked_out_at`, `due_at`, `status`, and, after return, `returned_at`, `condition`, `overdue_days`, and `late_fee_cents`. Its status is one of `active` or `returned`.
17. `CheckOutLoan` requires a new `loan_id`, an existing non-suspended patron, an `available` copy without an active loan reservation, and a `due_at` strictly later than `checked_out_at`. It rejects an already-existing loan with `ErrLoanAlreadyExists`, an unknown patron with `ErrPatronNotFound`, a suspended patron with `ErrPatronSuspended`, an unavailable copy with `ErrCopyNotAvailable`, and a non-later due date with `ErrInvalidDueDate`.
18. A copy has at most one active loan at a time; the active-loan constraint is enforced atomically with the loan write.
19. A successful `CheckOutLoan` creates an `active` loan and emits `LoanCheckedOut` carrying `loan_id`, `copy_id`, `patron_id`, `checked_out_at`, and `due_at`. `CheckoutCopyPolicy` then dispatches `MarkCopyOnLoan` so the copy becomes `on_loan`; if the loan is returned before that transition commits, `ReturnLoan` completes the copy transition before return disposition applies (rule 21).
20. `ReturnLoan` applies only to an `active` loan. It rejects an unknown loan with `ErrLoanNotFound`, an already-returned loan with `ErrLoanAlreadyReturned`, a condition other than `intact` or `damaged` with `ErrInvalidReturnCondition`, and a `returned_at` earlier than `checked_out_at` with `ErrInvalidReturnTime`.
21. A successful `ReturnLoan` sets the loan status to `returned`, records `returned_at`, `condition`, `overdue_days`, and `late_fee_cents`, releases the active-loan reservation, completes any still-pending checkout copy transition by recording the copy as `on_loan` for that loan in the same transaction, and emits `LoanReturned` carrying `loan_id`, `copy_id`, `patron_id`, `due_at`, `returned_at`, `condition`, `overdue_days`, and `late_fee_cents`.
22. A rejected `ReturnLoan` emits no event and triggers no return policy.
23. A loan is overdue when `returned_at` is strictly later than `due_at`. A return at exactly `due_at` is not overdue and has `overdue_days = 0`.
24. When a loan is overdue, `overdue_days` is the ceiling of the exact elapsed duration `(returned_at - due_at)` divided by 24 hours, expressed as an integer number of days.
25. `late_fee_cents` is `0` when `overdue_days = 0`; otherwise it is `overdue_days * 50` capped at `2000` cents.

## Return effects

26. `ReturnAuditPolicy` runs unconditionally for every `LoanReturned` event and dispatches `RecordReturnAudit`, so every accepted return records exactly one return audit entry.
27. `CopyDispositionPolicy` dispatches `RestockCopy` when the return condition is `intact` and dispatches `QuarantineCopy` when the return condition is `damaged`.
28. `LateFeePolicy` dispatches `AssessLateFee` when `overdue_days` is greater than `0` and dispatches nothing when the loan is not overdue.
29. The copy disposition and late fee rules are independent: a damaged and overdue return dispatches both `QuarantineCopy` and `AssessLateFee`, and still dispatches `RecordReturnAudit`.
30. A returned intact copy is never quarantined, and a returned damaged copy is never restocked.

## Late fees

31. A late fee is identified by `loan_id`, so at most one late fee exists per loan, and records `patron_id`, `amount_cents`, `overdue_days`, and `assessed_at`.
32. `AssessLateFee` requires `amount_cents > 0` and `overdue_days > 0`, rejecting otherwise with `ErrInvalidLateFee`.
33. If a late fee already exists for the same `loan_id` with the same `amount_cents`, `AssessLateFee` is an idempotent no-op and emits no event. If a fee already exists with a different `amount_cents`, `AssessLateFee` rejects with `ErrLateFeeConflict`.
34. A successful `AssessLateFee` emits `LateFeeAssessed` carrying `loan_id`, `patron_id`, `amount_cents`, `overdue_days`, and `assessed_at`.

## Return audit entries

35. A return audit entry is identified by `loan_id`, so at most one audit entry exists per returned loan, and records `copy_id`, `patron_id`, `returned_at`, `condition`, `overdue_days`, and `late_fee_cents`.
36. `RecordReturnAudit` records a new audit entry and emits `ReturnAuditRecorded` carrying `loan_id`, `copy_id`, `patron_id`, `returned_at`, `condition`, `overdue_days`, and `late_fee_cents`. If an audit entry already exists for the same `loan_id` with identical facts, the command is an idempotent no-op and emits no event; if the existing entry has different facts, the command rejects with `ErrReturnAuditConflict`.
37. Duplicate event delivery from the transactional outbox is absorbed by idempotent commands (`MarkCopyOnLoan`, `RestockCopy`, `QuarantineCopy`, `AssessLateFee`, `RecordReturnAudit`, `ErasePatronContact`, `SuspendPatron`, `ClearPatronSuspension`) without producing duplicate copy transitions, late fees, return audit entries, or suspension transitions.

## Suspension holds

38. A patron has an active suspension hold when `suspended = true`, with `suspended_at` recording when the hold was placed. A suspension hold blocks new `CheckOutLoan` requests. Existing loans and returns, patron reads, contact updates, and contact erasure remain allowed, and the hold survives contact erasure.
39. The patron late-fee count is the number of distinct persisted `late_fees` rows for that `patron_id` whose `assessed_at` is within the inclusive rolling 90-day window ending at the triggering late fee's `assessed_at` and, when a previous hold was cleared, is strictly later than `suspension_cleared_at`. Each `loan_id` contributes at most once, and duplicate `LateFeeAssessed` deliveries never increase the count.
40. `PatronSuspensionPolicy` dispatches `SuspendPatron` for every committed `LateFeeAssessed` event. `SuspendPatron` rejects an unknown patron with `ErrPatronNotFound`. When the patron already has an active hold or the late-fee count is less than 2, `SuspendPatron` succeeds as an idempotent no-op and emits no event. Otherwise it emits `PatronSuspended` carrying `patron_id`, `late_fee_count`, and `suspended_at`, and sets `suspended = true` and `suspended_at`; `suspended_at` equals the triggering late fee's `assessed_at`.
41. The repeated-late-fee threshold is at least 2 assessed late fees in the window defined by rule 39; every positive late fee for a distinct loan counts, including late fees persisted before the suspension-hold feature existed, regardless of `overdue_days` or fee amount.
42. `ClearPatronSuspension` rejects an unknown patron with `ErrPatronNotFound`. When the patron has no active hold, it succeeds as an idempotent no-op and emits no event. Otherwise it emits `PatronSuspensionCleared` carrying `patron_id` and `cleared_at`, sets `suspended = false` and clears `suspended_at`, and records `cleared_at` as the late-fee count baseline so only late fees with `assessed_at` strictly later than `cleared_at` count toward a future hold.
43. Contact erasure does not change `suspended`, `suspended_at`, or the late-fee count baseline; patron reads after erasure expose suspension state, and `ClearPatronSuspension` remains allowed after contact erasure.
44. Patron `full_name`, `email`, and `phone` never appear in `PatronSuspended` or `PatronSuspensionCleared` events, return audit entries, outbox rows, or published integration contracts.
45. Repeated `SuspendPatron`, repeated `ClearPatronSuspension`, and duplicate `LateFeeAssessed` deliveries produce at most one suspension or clearance transition and at most one corresponding event. Suspension decisions depend only on persisted late fees, the late-fee count baseline, issued command timestamps, and current patron state, so identical inputs produce identical outcomes across repeated runs.
