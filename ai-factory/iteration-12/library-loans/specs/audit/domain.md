# Audit Domain

1. An `AuditEntry` is an immutable record of a returned loan captured for compliance and operational review.
2. `ReturnAuditPolicy` runs unconditionally on every `lending.integration.copy_returned.v1` event regardless of damage or overdue status.
3. `RecordReturnAudit` is idempotent per `loan_id` via a unique constraint on `loan_id`: redelivering the same return event does not create duplicate audit entries.
4. Audit entries contain only opaque IDs, timestamps, `damaged`, and `overdue_days` (zero patron PII).
5. `audit_records` updates inline within each write transaction and supports listing audit records (eventual consistency target: `< 2s` after copy return via NATS JetStream).
