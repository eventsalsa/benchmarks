-- +goose Up
CREATE TABLE IF NOT EXISTS fines.fines (
    fine_id      UUID PRIMARY KEY,
    loan_id      UUID NOT NULL,
    patron_id    UUID NOT NULL,
    copy_id      UUID NOT NULL,
    overdue_days BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency     TEXT NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('open', 'paid', 'waived')),
    waive_reason TEXT,
    assessed_at  TIMESTAMPTZ NOT NULL,
    settled_at   TIMESTAMPTZ,
    version      BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_fines_loan_id
    ON fines.fines (loan_id);

CREATE TABLE IF NOT EXISTS fines.patron_fines (
    fine_id      UUID PRIMARY KEY,
    loan_id      UUID NOT NULL,
    patron_id    UUID NOT NULL,
    copy_id      UUID NOT NULL,
    overdue_days BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency     TEXT NOT NULL,
    status       TEXT NOT NULL CHECK (status IN ('open', 'paid', 'waived')),
    waive_reason TEXT,
    assessed_at  TIMESTAMPTZ NOT NULL,
    settled_at   TIMESTAMPTZ,
    version      BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_fines_patron_status
    ON fines.patron_fines (patron_id, status, assessed_at DESC, fine_id ASC);

-- +goose Down
DROP TABLE IF EXISTS fines.patron_fines;
DROP TABLE IF EXISTS fines.fines;
