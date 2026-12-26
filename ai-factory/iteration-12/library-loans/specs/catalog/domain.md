# Catalog Domain

1. A `Book` represents a bibliographic title with a unique non-empty `isbn`, non-empty `title`, and non-empty `author`.
2. `AddBook` rejects duplicate ISBNs or missing metadata.
3. A `Copy` represents a physical lending unit referencing an existing `book_id` with a unique non-empty `barcode` and lifecycle status in `{available, checked_out, quarantined, retired}`.
4. `AddCopy` creates a copy in `available` status and rejects unknown `book_id` values or duplicate barcodes.
5. `MarkCopyCheckedOut` transitions a copy from `available` to `checked_out` when triggered by `lending.integration.copy_checked_out.v1` and is idempotent if already `checked_out`.
6. When `lending.integration.copy_returned.v1` reports `damaged == false`, `CopyReturnDispositionPolicy` dispatches `RestockCopy`, transitioning the copy to `available`.
7. When `lending.integration.copy_returned.v1` reports `damaged == true`, `CopyReturnDispositionPolicy` dispatches `QuarantineCopy`, transitioning the copy to `quarantined` with reason `"returned damaged"`.
8. `ReleaseCopyFromQuarantine` requires a `quarantined` copy and transitions it back to `available`.
9. `RetireCopy` transitions an `available` or `quarantined` copy to `retired` (idempotent if already `retired`) and rejects retiring a `checked_out` copy.
10. `catalog_inventory` updates inline within each write transaction and reflects the current copy status for REST API reads.
