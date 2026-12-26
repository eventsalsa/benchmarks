-- +goose Up
CREATE SCHEMA IF NOT EXISTS audit;

CREATE TABLE IF NOT EXISTS audit.audit_records (
    audit_id UUID PRIMARY KEY,
    source_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    loan_id UUID NOT NULL,
    patron_id UUID NOT NULL,
    copy_id UUID NOT NULL,
    condition TEXT NOT NULL DEFAULT '',
    days_overdue INT NOT NULL DEFAULT 0,
    amount_cents BIGINT NOT NULL DEFAULT 0,
    currency TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    UNIQUE (source_event_id, event_type)
);

CREATE TABLE IF NOT EXISTS audit.audit_log (
    audit_id UUID PRIMARY KEY,
    source_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    loan_id UUID NOT NULL,
    patron_id UUID NOT NULL,
    copy_id UUID NOT NULL,
    condition TEXT NOT NULL DEFAULT '',
    days_overdue INT NOT NULL DEFAULT 0,
    amount_cents BIGINT NOT NULL DEFAULT 0,
    currency TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_log_loan ON audit.audit_log (loan_id, occurred_at ASC);
CREATE INDEX IF NOT EXISTS idx_audit_log_patron ON audit.audit_log (patron_id, occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_log_copy ON audit.audit_log (copy_id, occurred_at DESC);

-- +goose Down
DROP TABLE IF EXISTS audit.audit_log;
DROP TABLE IF EXISTS audit.audit_records;
DROP SCHEMA IF EXISTS audit;
