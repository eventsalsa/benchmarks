# Lending Bounded Context

Owns physical library copy availability, active patron loans, return condition disposition, and the `catalog_copies` read model.

## Business Rules

1. A copy is cataloged with non-empty `copy_id`, `isbn`, `title`, `cataloged_by`, and valid RFC3339 `cataloged_at` timestamp (trimmed strings must be non-empty). Cataloging emits `CopyCataloged` and sets the copy status to `available`.
2. Cataloging a `copy_id` that already exists is rejected with `copy already cataloged`.
3. Checking out a copy requires a non-empty `copy_id`, `loan_id`, `patron_id`, valid RFC3339 `checked_out_at`, and valid RFC3339 `due_at` strictly after `checked_out_at`, with a loan window of at most 30 days (720 hours). Invalid checkout inputs are rejected with `invalid loan request`.
4. Checking out a copy that has not been cataloged is rejected with `copy not found`.
5. Checking out a copy whose status is not `available` (for example `checked_out`, `pending_inspection`, or `quarantined`) is rejected with `copy not available`. A valid checkout emits `LoanCheckedOut`, records `active_loan_id` and `borrower_id`, and sets the copy status to `checked_out`.
6. Returning a copy via `ReturnCopy` (by `Patron`) requires a non-empty `copy_id`, `loan_id`, `returned_by`, valid RFC3339 `returned_at`, and `condition` equal to either `good` or `damaged`. Any other condition or empty required field is rejected with `invalid return condition`.
7. Returning a copy that has not been cataloged is rejected with `copy not found`.
8. Returning a copy with the exact `loan_id` matching the copy's most recently completed return (`last_returned_loan_id`) is accepted as an idempotent no-op that emits zero events and leaves aggregate state and version unchanged.
9. Returning a copy whose status is not `checked_out`, or whose `active_loan_id` does not match the requested `loan_id` (and is not an idempotent repeat of `last_returned_loan_id`), or whose `returned_by` does not match the active `borrower_id`, is rejected with `loan not active`.
10. A valid return emits `LoanReturned`, clears `active_loan_id` and `borrower_id`, records `last_returned_loan_id`, `last_return_condition`, and sets the copy status to `pending_inspection`.
11. `ReturnDispositionPolicy` inspects each committed `LoanReturned` event: when `condition` is `good`, it dispatches `RestockCopy`; when `condition` is `damaged`, it dispatches `QuarantineDamagedCopy` with reason `"damaged on return"`.
12. `RestockCopy` requires non-empty `copy_id`, `loan_id`, and valid RFC3339 `restocked_at` (`invalid return condition`), an existing copy (`copy not found`), and either `pending_inspection` status with `loan_id` equal to `last_returned_loan_id` or an already-restocked copy (`status == available` and `last_returned_loan_id == cmd.LoanID`) accepted as an idempotent no-op. Any other state or `loan_id` mismatch is rejected with `copy not pending disposition`. A valid restock emits `CopyRestocked` and sets the copy status to `available`.
13. `QuarantineDamagedCopy` requires non-empty `copy_id`, `loan_id`, `reason`, and valid RFC3339 `quarantined_at` (`invalid return condition`), an existing copy (`copy not found`), and either `pending_inspection` status with `loan_id` equal to `last_returned_loan_id` or an already-quarantined copy (`status == quarantined` and `last_returned_loan_id == cmd.LoanID`) accepted as an idempotent no-op. Any other state or `loan_id` mismatch is rejected with `copy not pending disposition`. A valid quarantine emits `CopyQuarantined`, stores `quarantine_reason`, and sets the copy status to `quarantined`.
14. `ClearDamagedCopy` (by `Librarian`) requires non-empty trimmed `copy_id`, `cleared_by`, and valid RFC3339 `cleared_at` (`notes` is optional and trimmed); invalid input is rejected with `invalid clearance`. Clearing a copy that has not been cataloged is rejected with `copy not found`. Clearing a copy whose status is not `quarantined` is rejected with `copy not quarantined`. A valid clearance emits `DamagedCopyCleared`, clears `quarantine_reason`, and sets the copy status to `available` so it can be checked out again.
15. Every committed `LoanReturned` event publishes the `lending.integration.loan_returned.v1` contract via `"LoanReturned Outbound ACL"`.

## Read Models & Freshness

16. The `catalog_copies` read model is maintained inline inside the same PostgreSQL transaction as every `LoanCopy` mutation, providing read-your-own-writes consistency (`0ms` staleness after command commit) for `GetCopy` and `ListCopies` queries.
17. Return disposition (`RestockCopy` or `QuarantineDamagedCopy`) runs asynchronously via the transactional SQL outbox forwarder and Watermill router; under normal load, copies transition out of `pending_inspection` within 2 seconds of `ReturnCopy` commit.
