# Loans Bounded Context

## Rules

1. A `Loan` links one `patron_id` and one `copy_id` with statuses `active` and `returned`, `checked_out_at`, `due_at`, and optional `returned_at` and `return_condition` (`intact` or `damaged`).
2. Default loan duration is 14 calendar days from `checked_out_at`.
3. A patron may hold at most 5 active loans concurrently.
4. `CheckoutCopy` validates inside the write transaction that the patron's synced `PatronRef` status is `active`, the copy's synced `CopyRef` status is `available`, the patron has fewer than 5 active loans, and no other active loan exists for `copy_id` (enforced by a partial unique index `WHERE status = 'active'`).
5. `ReturnCopy` accepts `condition` (`intact` or `damaged`) and `returned_at` (defaults to current UTC time when omitted). Already returned loans and unknown conditions are rejected.
6. Late fee formula: when `returned_at` is strictly after `due_at`, compute `days_overdue = ceil((returned_at - due_at) / 24h)` (minimum `1` day) and `amount_cents = days_overdue * 100` (`USD`, `$1.00` per overdue day).
7. On `ReturnCopy`, emit all applicable outcomes atomically in the same transaction:
   - Always emit `CopyReturnedIntact` if `condition == "intact"`, or `CopyReturnedDamaged` if `condition == "damaged"`.
   - Additionally emit `LoanLateFeeIncurred` whenever `days_overdue > 0` (so a copy that is both damaged and overdue emits both `CopyReturnedDamaged` and `LoanLateFeeIncurred`).
8. The `patron_loans` read model is updated inline in the same transaction as every loan state change and exposes active and historical loans per patron, including `return_condition`, `days_overdue`, and `late_fee_cents`.
9. `PatronRef` and `CopyRef` are maintained asynchronously from `patrons` and `catalog` published integration contracts via Inbound ACLs.
