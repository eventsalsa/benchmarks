# Audit Bounded Context

1. The `audit` context records an immutable, append-only audit entry (`AuditEntry`) for every returned loan.
2. `LoanReturnAuditPolicy` subscribes unconditionally to `lending.integration.loan_returned.v1` and dispatches `RecordLoanReturnAudit` on every return (intact, damaged, on-time, overdue, or both damaged and overdue).
3. `RecordLoanReturnAudit` is idempotent per `loan_id` via a unique constraint on `audit.return_audit_entries(loan_id)` so duplicate redelivery produces a single audit record (no-op on duplicate).
4. Audit records store zero patron contact PII (`email`, `phone`, `address`).
5. Read queries return `return_audit_log` entries ordered newest-first, accessible only to `librarian` and `auditor` roles (`403` for `patron`). Target latency < 200ms p95.
