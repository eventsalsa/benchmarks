# Lending Domain Rules

## Patrons, Contact Info Privacy & Suspension Holds

1. A patron registration (`RegisterPatron`) requires a non-empty `patron_id`, non-empty `full_name`, valid non-empty `email` (no internal whitespace, non-empty local part, domain containing at least one `.`), and non-empty `phone`. Empty, whitespace-only, or malformed values are rejected with `invalid patron input`.
2. Patron email addresses are normalized (`trim` + `lowercase`) for uniqueness enforcement. Registering or updating a patron with an email already assigned to another non-erased (`active` or `suspended`) patron is rejected with `email already registered`. Re-registering an existing non-erased (`active` or `suspended`) `patron_id` with identical `full_name`, normalized `email`, and `phone` is an idempotent no-op (preserving current status); mismatching attributes are rejected with `invalid patron input`.
3. Patron `email` and `phone` are erasable personal data encrypted at rest under a per-patron Data Encryption Key (DEK) identified by the opaque `patron_id`.
4. Updating contact info (`UpdatePatronContact`) requires an existing non-erased patron (allowed for both `active` and `suspended` patrons) and valid non-empty `email` and `phone`. Unknown patrons are rejected with `patron not found`; erased patrons are rejected with `patron erased`; invalid or blank `email`/`phone` values are rejected with `invalid patron input`; identical email and phone values return an idempotent no-op.
5. Re-registering a `patron_id` whose DEK has already been destroyed is rejected with `patron key destroyed`.
6. Erasing a patron (`ErasePatron`) destroys the patron's DEK, records a permanent erasure tombstone, scrubs stored ciphertext and email blind-index lookup values, and transitions the patron to `erased` (allowed from either `active` or `suspended`). Repeating `ErasePatron` on an already erased patron is an idempotent no-op. Unknown patrons are rejected with `patron not found`.
7. Suspending a patron (`SuspendPatron`) is a policy-driven command triggered by `PatronStandingPolicy` when a patron accumulates at least `2` assessed late fees (`late_fee_count >= 2`) since registration or since the most recent `LiftPatronSuspension` (`assessed_seq > suspension_lifted_after_seq`). All assessed late fees count regardless of payment status. It transitions an `active` patron to `suspended` with `reason = "repeated late fees"` and records `late_fee_count` and `suspended_at`. Repeating `SuspendPatron` on an already `suspended` patron is an idempotent no-op. Unknown patrons are rejected with `patron not found`; erased patrons are rejected with `patron erased`; non-positive `late_fee_count` or blank `reason` is rejected with `invalid patron input`.
8. Lifting a patron suspension (`LiftPatronSuspension`) transitions a `suspended` patron back to `active`, clears `suspension_reason` and `suspended_at`, and records `suspension_lifted_at` alongside the monotonic `suspension_lifted_after_seq` baseline (`MAX(assessed_seq)` for that patron) so only late fees assessed *after* the lift count toward triggering a subsequent suspension, independent of caller-supplied `returned_at` timestamps. Unknown patrons are rejected with `patron not found`; erased patrons are rejected with `patron erased`; patrons who are not currently `suspended` are rejected with `patron not suspended`.

## Copies & Availability

9. Registering a copy (`RegisterCopy`) requires non-empty `copy_id`, `isbn`, `title`, and `author`. New copies start in status `available`. Duplicate `copy_id` registration is rejected with `copy already exists`.
10. Marking a copy borrowed (`MarkCopyBorrowed`) transitions an `available` copy to `borrowed` for the given `loan_id`. If the copy is already `borrowed` for the same `loan_id`, it is an idempotent no-op. If the copy is `borrowed` for another loan or `quarantined`, it is rejected with `copy not available`.
11. Restocking a copy (`RestockCopy`) requires a non-empty `loan_id` and transitions a `borrowed` copy whose `active_loan_id` matches `loan_id` back to `available`. If already `available` with no active loan, it is an idempotent no-op. Otherwise it is rejected with `copy not borrowed`.
12. Quarantining a copy (`QuarantineCopy`) requires a non-empty `loan_id` and transitions a `borrowed` copy whose `active_loan_id` matches `loan_id` to `quarantined` with a reason (e.g., `"damaged on return"`). If already `quarantined`, it is an idempotent no-op. Otherwise it is rejected with `copy not borrowed`. Quarantined copies cannot be checked out until restored out-of-band.

## Loans & Return Outcomes

13. Opening a loan (`OpenLoan`) requires non-empty `loan_id`, `copy_id`, and `patron_id`, an `active` (non-erased, non-suspended) patron, and an `available` copy. Opening a loan for a `suspended` patron is rejected with `patron suspended`. The default loan period is 14 calendar days from `borrowed_at` when `due_at` is omitted; if supplied, `due_at` must be strictly after `borrowed_at`. Re-opening an existing active `loan_id` with matching `copy_id` and `patron_id` is an idempotent no-op; re-opening a returned `loan_id` is rejected with `loan already returned`.
14. At most one `active` loan may exist per `copy_id` at any time. Attempting to open a second concurrent loan for the same copy (or reusing an active `loan_id` with different `copy_id`/`patron_id`) is rejected with `copy not available`.
15. Returning a loan (`ReturnLoan`) requires an existing `active` loan and a `condition` of either `"intact"` or `"damaged"`. Returning an already-active loan remains allowed while the patron is `suspended`. Any other condition is rejected with `invalid return condition`. Unknown loans are rejected with `loan not found`. Returning an already returned loan is rejected with `loan already returned`.
16. Overdue days are computed by rounding up strictly past `due_at` to whole 24-hour periods (ceiling): if `returned_at <= due_at`, `overdue_days` is `0`; otherwise `overdue_days = ceil((returned_at - due_at) / 24h)` (for example, 1 minute late is `1` day, and 25 hours late is `2` days).
17. Every `LoanReturned` event triggers `LoanReturnPolicy` asynchronously via transactional messaging:
    - Always (unguarded): dispatches `RecordAuditEntry` to record an immutable audit entry with `loan_id`, `copy_id`, `patron_id`, `condition`, `overdue_days`, and `recorded_at`.
    - When `condition == "intact"`: dispatches `RestockCopy` to return the copy to `available`.
    - When `condition == "damaged"`: dispatches `QuarantineCopy` to move the copy to `quarantined`.
    - When `overdue_days > 0`: dispatches `AssessLateFee` to assess a late fee.
18. A returned copy can be both `damaged` and `overdue`; in that case `LoanReturnPolicy` executes all three matching branches independently (`RecordAuditEntry`, `QuarantineCopy`, and `AssessLateFee`).
19. Every `LoanReturned` event publishes the immutable versioned integration contract `lending.integration.loan_returned.v1` containing non-PII loan identifiers, timestamps, `condition`, and `overdue_days`.

## Late Fees & Audit Entries

20. The late fee formula is `amount_cents = overdue_days * 50` ($0.50 per overdue day, including partial first day past `due_at`).
21. `AssessLateFee` requires positive `overdue_days` and `amount_cents` matching `overdue_days * 50`. Re-assessing a late fee for the same `loan_id` / `late_fee_id` is an idempotent no-op. Every newly emitted `LateFeeAssessed` event triggers `PatronStandingPolicy` asynchronously via transactional messaging; when the patron has `2` or more assessed late fees since registration or the last lift baseline (`assessed_seq > suspension_lifted_after_seq`, regardless of payment status or client `returned_at` timestamps), `PatronStandingPolicy` dispatches `SuspendPatron`.
22. `PayLateFee` transitions an `unpaid` late fee to `paid`. Paying an already paid late fee is an idempotent no-op. Unknown late fees are rejected with `late fee not found`.
23. `RecordAuditEntry` records one immutable audit entry per `loan_id` (`audit_id` derived deterministically from `loan_id`). Re-recording an existing `audit_id` is an idempotent no-op.

## Read Models & Freshness SLAs

24. `patron_directory`, `copy_catalog`, `loan_views`, `late_fee_views`, and `audit_trail` are inline read models updated in the same transaction as their owning aggregate write and are immediately consistent on `query.Bus` reads after command commit.
25. Downstream side effects triggered by `LoanCheckoutPolicy`, `LoanReturnPolicy`, and `PatronStandingPolicy` run asynchronously over the transactional outbox and message broker, converging within 5 seconds under normal load.
26. Reading an erased patron from `patron_directory` succeeds with redacted empty strings for `email` and `phone` and status `erased`.
