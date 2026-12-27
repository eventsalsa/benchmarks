# Catalog Bounded Context

1. The `catalog` context owns bibliographic titles (`Book`) and physical lendable items (`Copy`).
2. Each `Book` requires a unique normalized `isbn`, non-empty `title`, non-empty `author`, and valid `published_year` (between 1450 and current year + 1).
3. Each `Copy` belongs to an existing `Book` (checked via same-schema foreign key / lookup), carries a unique non-empty `barcode`, and starts in status `available`.
4. Allowed `Copy` statuses are `available`, `checked_out`, `quarantined`, and `retired`.
5. `MarkCopyCheckedOut` moves an `available` copy to `checked_out` upon receiving `lending.integration.loan_checked_out.v1`. Duplicate delivery for the same `loan_id` is idempotent (no-op).
6. When `lending.integration.loan_returned.v1` arrives with `condition = "intact"`, `CopyReturnPolicy` dispatches `RestockCopy`, moving the copy back to `available` and publishing `catalog.integration.copy_restocked.v1`.
7. When `lending.integration.loan_returned.v1` arrives with `condition = "damaged"`, `CopyReturnPolicy` dispatches `QuarantineCopy`, moving the copy to `quarantined` (recording `reason` from return notes or default damage reason) and publishing `catalog.integration.copy_quarantined.v1`.
8. `ReleaseQuarantine` moves a `quarantined` copy back to `available` and publishes `catalog.integration.copy_restocked.v1` so `lending` marks it available again.
9. `RetireCopy` permanently retires a non-retired copy (`available`, `checked_out`, or `quarantined`) with a non-empty `reason` and publishes `catalog.integration.copy_retired.v1`. Retired copies cannot be restocked, quarantined, or released.
10. Read queries serve `book_catalog` and `copy_inventory` from inline projections (< 200ms p95).
