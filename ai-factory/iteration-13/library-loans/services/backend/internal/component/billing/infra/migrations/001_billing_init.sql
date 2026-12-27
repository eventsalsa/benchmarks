-- +goose Up
CREATE TABLE IF NOT EXISTS billing.fines (
    fine_id       TEXT PRIMARY KEY,
    loan_id       TEXT NOT NULL,
    patron_id     TEXT NOT NULL,
    copy_id       TEXT NOT NULL,
    overdue_days  BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),
    currency      TEXT NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('unpaid', 'paid', 'waived')),
    waiver_reason TEXT NOT NULL DEFAULT '',
    assessed_at   TIMESTAMPTZ NOT NULL,
    settled_at    TIMESTAMPTZ,
    version       BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_billing_fines_loan_id
    ON billing.fines (loan_id);

CREATE TABLE IF NOT EXISTS billing.patron_fines (
    fine_id       TEXT PRIMARY KEY,
    loan_id       TEXT NOT NULL,
    patron_id     TEXT NOT NULL,
    copy_id       TEXT NOT NULL,
    overdue_days  BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),
    currency      TEXT NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('unpaid', 'paid', 'waived')),
    waiver_reason TEXT NOT NULL DEFAULT '',
    assessed_at   TIMESTAMPTZ NOT NULL,
    settled_at    TIMESTAMPTZ,
    version       BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_fines_patron_assessed
    ON billing.patron_fines (patron_id, assessed_at DESC, fine_id ASC);

-- +goose Down
DROP TABLE IF EXISTS billing.patron_fines;
DROP TABLE IF EXISTS billing.fines;
