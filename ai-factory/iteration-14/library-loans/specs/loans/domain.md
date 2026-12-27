# Loans Domain Rules

1. Every loan is identified by a unique `loan_id` (UUID) linking one `patron_id` to one `copy_id` with status `active` or `returned`.
2. Standard loan duration is 14 calendar days: `due_at = checked_out_at + 14 * 24h`.
3. A patron may hold at most 5 concurrent `active` loans; a sixth concurrent checkout is rejected with `"patron loan limit exceeded"`.
4. Only patrons synchronized as `active` via `patrons.integration.*` are eligible to check out copies; unknown, `suspended` (including patrons automatically suspended when unpaid fines reach or exceed `$10.00 USD`), or `erased` patrons are rejected with `"patron not eligible"`. Once a `Manager` reinstates the patron or overrides the suspension, `patrons.integration.patron_reinstated.v1` restores eligibility asynchronously.
5. Only copies synchronized as `available` via `catalog.integration.*` are eligible to be checked out; unknown, `checked_out`, `quarantined`, or `retired` copies are rejected with `"copy not available"`.
6. Double-checkout of the same `copy_id` is prevented atomically inside the `loans` database transaction; a concurrent checkout for an already-checked-out copy is rejected with `"copy already checked out"`.
7. `ReturnCopy` requires an existing `active` loan (unknown loan rejected with `"loan not found"`, already-returned loan rejected with `"loan already returned"`).
8. `ReturnCopy` computes `overdue_days = floor((returned_at - due_at) / 24h)` when `returned_at > due_at`, and `0` otherwise.
9. `CopyReturned` always carries `damaged` (`bool`) and `overdue_days` (`int64`) and is published via `loans.integration.copy_returned.v1` so downstream contexts react independently:
   - `audit` always records an audit entry.
   - `catalog` restocks intact copies (`damaged == false`) or quarantines damaged copies (`damaged == true`).
   - `fines` assesses a late fee when overdue (`overdue_days > 0`).
   - When a copy is both damaged and overdue, both quarantine and late fee assessment execute independently alongside audit recording.
10. Read queries expose patron loans via the `patron_loans` inline projection (`GET /v1/loans/{loan_id}`, `GET /v1/patrons/{patron_id}/loans`).
