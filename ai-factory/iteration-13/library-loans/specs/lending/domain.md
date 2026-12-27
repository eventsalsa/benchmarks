# Lending Bounded Context

1. The `lending` context owns active and returned `Loan` records and maintains local eligibility/availability lookup aggregates (`PatronStanding`, `CopyAvailability`) synchronized asynchronously from `patrons` and `catalog` integration contracts.
2. Default loan duration is 14 days when `due_at` is omitted at checkout. An explicit `due_at` must be strictly after `checked_out_at`.
3. `CheckoutCopy` requires:
   - `patron_standings` row exists with status `active` (suspended or closed/erased patrons are rejected).
   - `copy_availability` row exists with status `available` (quarantined or retired copies are rejected).
   - No active loan already exists for `copy_id`, enforced atomically by a same-transaction PostgreSQL partial unique index (`UNIQUE (copy_id) WHERE status = 'active'`).
4. `CheckoutCopy` commits the `Loan` row, updates `patron_loans` inline, and inserts `lending.integration.loan_checked_out.v1` into the transactional SQL outbox in a single database transaction.
5. `ReturnCopy` accepts `condition` strictly in `{"intact", "damaged"}` and an optional `returned_at` timestamp (defaults to server UTC clock when omitted; must not precede `checked_out_at`).
6. Overdue days are computed deterministically: if `returned_at <= due_at`, `overdue_days = 0`; otherwise `overdue_days = ceil((returned_at - due_at) / 24h)` (minimum `1` whenever strictly past `due_at`).
7. Returning an already returned or unknown loan is rejected.
8. `ReturnCopy` commits the returned `Loan` state, updates `patron_loans` inline, and inserts `lending.integration.loan_returned.v1` into the transactional SQL outbox in a single database transaction.
9. Downstream reactions to `lending.integration.loan_returned.v1` run independently per bounded context: `audit` always records an audit entry, `catalog` restocks intact copies or quarantines damaged copies, and `billing` assesses a late fee when `overdue_days > 0`. Both quarantine and late fee apply when a copy is returned both damaged and overdue.
10. Inbound contract handlers in `PatronSyncPolicy` and `CopySyncPolicy` are idempotent against duplicate redelivery (no-op when target status already matches or entity is already closed/retired).
11. `lending` stores zero patron contact PII; `patron_loans` serves `librarian`, `auditor`, and owning `patron` queries (< 200ms p95).
