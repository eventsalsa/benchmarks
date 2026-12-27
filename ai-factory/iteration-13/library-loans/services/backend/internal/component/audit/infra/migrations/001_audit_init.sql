-- +goose Up
CREATE TABLE IF NOT EXISTS audit.return_audit_entries (
    audit_id     TEXT PRIMARY KEY,
    loan_id      TEXT NOT NULL,
    patron_id    TEXT NOT NULL,
    copy_id      TEXT NOT NULL,
    condition    TEXT NOT NULL CHECK (condition IN ('intact', 'damaged')),
    overdue_days BIGINT NOT NULL CHECK (overdue_days >= 0),
    returned_at  TIMESTAMPTZ NOT NULL,
    due_at       TIMESTAMPTZ NOT NULL,
    recorded_at  TIMESTAMPTZ NOT NULL,
    version      BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_entries_loan_id
    ON audit.return_audit_entries (loan_id);

CREATE TABLE IF NOT EXISTS audit.return_audit_log (
    audit_id     TEXT PRIMARY KEY,
    loan_id      TEXT NOT NULL,
    patron_id    TEXT NOT NULL,
    copy_id      TEXT NOT NULL,
    condition    TEXT NOT NULL CHECK (condition IN ('intact', 'damaged')),
    overdue_days BIGINT NOT NULL CHECK (overdue_days >= 0),
    returned_at  TIMESTAMPTZ NOT NULL,
    due_at       TIMESTAMPTZ NOT NULL,
    recorded_at  TIMESTAMPTZ NOT NULL,
    version      BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_return_audit_log_recorded
    ON audit.return_audit_log (recorded_at DESC, audit_id ASC);

-- +goose Down
DROP TABLE IF EXISTS audit.return_audit_log;
DROP TABLE IF EXISTS audit.return_audit_entries;
