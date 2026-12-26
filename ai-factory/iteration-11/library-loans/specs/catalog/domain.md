# Catalog Bounded Context

## Rules

1. A `Book` represents bibliographic metadata (`isbn`, `title`, `author`) with unique non-empty `isbn`.
2. A `Copy` represents a physical lendable item linked to an existing `Book`, identified by `copy_id` and unique non-empty `barcode`.
3. Copy lifecycle statuses are `available`, `checked_out`, `quarantined`, and `retired`.
4. `AddCopy` creates a copy in `available` status and rejects unknown books or duplicate barcodes.
5. `MarkCopyCheckedOut` is triggered exclusively by `loans.integration.copy_checked_out.v1` and transitions an `available` copy to `checked_out`.
6. `RestockCopy` is triggered exclusively by `loans.integration.copy_returned_intact.v1` and transitions a non-retired copy back to `available`.
7. `QuarantineCopy` is triggered exclusively by `loans.integration.copy_returned_damaged.v1` and transitions a non-retired copy to `quarantined` with reason `returned_damaged`.
8. `ReleaseCopyFromQuarantine` transitions a `quarantined` copy back to `available` and publishes `catalog.integration.copy_restocked.v1`.
9. `RetireCopy` transitions an `available` or `quarantined` copy to `retired`; checked-out or already retired copies are rejected.
10. The `catalog_inventory` read model is updated inline in the same transaction as every book and copy write.
