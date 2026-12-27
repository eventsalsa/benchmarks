-- +goose Up
CREATE TABLE IF NOT EXISTS audit.audit_records (
    record_id    UUID PRIMARY KEY,
    action       TEXT NOT NULL CHECK (action IN ('copy_checked_out', 'copy_returned')),
    loan_id      UUID NOT NULL,
    patron_id    UUID NOT NULL,
    copy_id      UUID NOT NULL,
    damaged      BOOLEAN NOT NULL DEFAULT FALSE,
    overdue_days BIGINT NOT NULL DEFAULT 0,
    occurred_at  TIMESTAMPTZ NOT NULL,
    version      BIGINT NOT NULL DEFAULT 1 CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_records_action_loan
    ON audit.audit_records (action, loan_id);

CREATE INDEX IF NOT EXISTS idx_audit_records_filters
    ON audit.audit_records (patron_id, copy_id, loan_id, action, occurred_at DESC, record_id ASC);

-- +goose Down
DROP TABLE IF EXISTS audit.audit_records;
