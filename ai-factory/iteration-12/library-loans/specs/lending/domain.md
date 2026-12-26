# Lending Domain

1. A `Loan` represents the checkout lifecycle of a single physical copy to a single patron, with status in `{active, returned}`.
2. `CheckoutCopy` requires non-empty `patron_id` and `copy_id` values and a `due_at` strictly after `checked_out_at` (default loan period: 14 days when omitted by the API).
3. At most one `active` loan may exist per `copy_id` at any time, enforced via a partial unique index on active loans (`WHERE status = 'active'`).
4. Before dispatching `CheckoutCopy`, the delivery edge verifies that the patron exists, is not erased (`410 Gone`), and is not suspended (`409 Conflict`) via `patrons` query bus, and that the copy exists and is `available` (not `checked_out`, `quarantined`, or `retired`) via `catalog` query bus.
5. `ReturnCopy` requires an `active` loan and rejects unknown or already-returned loans.
6. `overdue_days` is computed as `max(0, ceil((returned_at - due_at) / 24h))` in whole calendar 24-hour increments.
7. `CopyReturned` carries both `damaged` and `overdue_days` so downstream contexts (`audit`, `catalog`, `fines`) evaluate return disposition independently without coupling their transactions.
8. `patron_loans` updates inline within each write transaction and supports listing loans by `patron_id` within immediate read-after-write freshness.
9. Published contracts `lending.integration.copy_checked_out.v1` and `lending.integration.copy_returned.v1` contain only opaque IDs, timestamps, `damaged`, and `overdue_days` (zero patron PII).
