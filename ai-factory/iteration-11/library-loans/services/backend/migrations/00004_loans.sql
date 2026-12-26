-- +goose Up
CREATE SCHEMA IF NOT EXISTS loans;

CREATE TABLE IF NOT EXISTS loans.patron_refs (
    patron_id UUID PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    version BIGINT NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS loans.copy_refs (
    copy_id UUID PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    version BIGINT NOT NULL,
    synced_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS loans.loans (
    loan_id UUID PRIMARY KEY,
    patron_id UUID NOT NULL,
    copy_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    return_condition TEXT NOT NULL DEFAULT '',
    days_overdue INT NOT NULL DEFAULT 0,
    late_fee_cents BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_loans_active_copy
    ON loans.loans (copy_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_loans_patron_status
    ON loans.loans (patron_id, status);

CREATE TABLE IF NOT EXISTS loans.patron_loans (
    loan_id UUID PRIMARY KEY,
    patron_id UUID NOT NULL,
    copy_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    return_condition TEXT NOT NULL DEFAULT '',
    days_overdue INT NOT NULL DEFAULT 0,
    late_fee_cents BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_patron_loans_patron
    ON loans.patron_loans (patron_id, checked_out_at DESC);

-- +goose Down
DROP TABLE IF EXISTS loans.patron_loans;
DROP TABLE IF EXISTS loans.loans;
DROP TABLE IF EXISTS loans.copy_refs;
DROP TABLE IF EXISTS loans.patron_refs;
DROP SCHEMA IF EXISTS loans;
