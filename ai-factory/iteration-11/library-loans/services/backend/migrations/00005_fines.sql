-- +goose Up
CREATE SCHEMA IF NOT EXISTS fines;

CREATE TABLE IF NOT EXISTS fines.fines (
    fine_id UUID PRIMARY KEY,
    loan_id UUID NOT NULL UNIQUE,
    patron_id UUID NOT NULL,
    days_overdue INT NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('unpaid', 'paid', 'waived')),
    waive_reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL,
    assessed_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS fines.patron_fines (
    fine_id UUID PRIMARY KEY,
    loan_id UUID NOT NULL,
    patron_id UUID NOT NULL,
    days_overdue INT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('unpaid', 'paid', 'waived')),
    waive_reason TEXT NOT NULL DEFAULT '',
    assessed_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_patron_fines_patron
    ON fines.patron_fines (patron_id, assessed_at DESC);

-- +goose Down
DROP TABLE IF EXISTS fines.patron_fines;
DROP TABLE IF EXISTS fines.fines;
DROP SCHEMA IF EXISTS fines;
