# Return Copy Journey

1. Returning a loan commits `lending.loans` state, updates `lending.patron_loans`, and inserts `lending.integration.loan_returned.v1` into `lending.outbox` in one atomic transaction.
2. Three independent NATS JetStream consumer groups fan out from `lending.integration.loan_returned.v1`:
   - `audit`: unconditionally records `audit.return_audit_entries` and `audit.return_audit_log`.
   - `catalog`: restocks the copy when `condition == "intact"`, or quarantines it when `condition == "damaged"`.
   - `billing`: assesses a late fee (`overdue_days * 150` cents USD) when `overdue_days > 0`.
3. When a copy is returned both damaged and overdue, both `catalog` quarantine and `billing` late-fee assessment execute independently alongside the `audit` record.
4. A failure in any one downstream consumer retries and dead-letters solely in that context's DLQ without blocking or re-running sibling consumers.
5. End-to-end eventual-consistency target across all three downstream projections is < 5 seconds under normal load (E2E tests use bounded polling up to 20 seconds, never fixed sleeps).
