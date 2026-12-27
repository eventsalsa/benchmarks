# Audit Domain Rules

1. Every audit record is identified by a unique `record_id` (UUID) and is strictly immutable (append-only; no update or delete commands).
2. `CheckoutAuditPolicy` records an audit entry with `action = "copy_checked_out"` for every `loans.integration.copy_checked_out.v1` event.
3. `ReturnAuditPolicy` records an audit entry with `action = "copy_returned"` for every `loans.integration.copy_returned.v1` event, regardless of whether the copy was intact, damaged, on time, overdue, or both damaged and overdue.
4. Each audit entry captures `loan_id`, `patron_id`, `copy_id`, `damaged`, `overdue_days`, and `occurred_at`. It never contains patron contact PII.
5. `RecordAuditEntry` is idempotent per `(action, loan_id)` so duplicate broker delivery never creates duplicate audit records for the same checkout or return.
6. Read queries expose audit records via the `audit_records` inline projection (`GET /v1/audit-records`), supporting optional filtering by `patron_id`, `copy_id`, `loan_id`, and `action`.
