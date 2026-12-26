# Audit Bounded Context

## Rules

1. Every `AuditRecord` is immutable once written and contains strictly non-PII opaque identifiers (`loan_id`, `patron_id`, `copy_id`), action metadata (`condition`, `days_overdue`, `amount_cents`, `currency`), and `occurred_at`.
2. Every copy checkout records a `CheckoutAuditRecorded` entry via `loans.integration.copy_checked_out.v1`.
3. Every copy return—whether `intact` or `damaged`, on-time or overdue—records a `ReturnAuditRecorded` entry via `loans.integration.copy_returned_intact.v1` or `loans.integration.copy_returned_damaged.v1`.
4. Every overdue late fee records a `LateFeeAuditRecorded` entry via `loans.integration.loan_late_fee_incurred.v1`.
5. Inbound handlers are idempotent on `(source_event_id, event_type)` so broker redeliveries never duplicate audit entries.
6. The `audit_log` read model is updated inline in the same transaction as each audit write and supports filtering by `loan_id`, `patron_id`, `copy_id`, and `event_type`.
