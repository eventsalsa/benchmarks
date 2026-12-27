# Catalog Domain Rules

1. Every physical book copy is identified by a unique `copy_id` (UUID) and begins in status `available` upon registration.
2. `isbn`, `title`, `author`, and `branch` are required and must be non-empty after trimming whitespace.
3. Valid copy statuses are `available`, `checked_out`, `quarantined`, and `retired`.
4. `MarkCopyCheckedOut` (triggered asynchronously by `loans.integration.copy_checked_out.v1`) transitions an `available` copy to `checked_out`.
5. `RestockCopy` (triggered asynchronously by `loans.integration.copy_returned.v1` when `damaged == false`) transitions a non-retired copy back to `available`.
6. `QuarantineCopy` (triggered asynchronously by `loans.integration.copy_returned.v1` when `damaged == true`) transitions a non-retired copy to `quarantined`.
7. `ReleaseCopyFromQuarantine` transitions a `quarantined` copy back to `available`; it is rejected for copies in any other status.
8. `RetireCopy` permanently transitions a copy to `retired`; it is rejected if the copy is currently `checked_out` or already `retired`.
9. Every registration and status transition publishes a versioned `catalog.integration.*` event carrying `copy_id`, status, and occurrence timestamp.
10. Read queries expose catalog copies via the `catalog_copies` inline projection (`GET /v1/copies`, `GET /v1/copies/{copy_id}`), supporting optional filtering by `status`, `isbn`, and `branch`.
