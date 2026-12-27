-- +goose Up
CREATE TABLE IF NOT EXISTS loans.patron_eligibility (
    patron_id  UUID PRIMARY KEY,
    status     TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    updated_at TIMESTAMPTZ NOT NULL,
    version    BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS loans.copy_availability (
    copy_id    UUID PRIMARY KEY,
    status     TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    updated_at TIMESTAMPTZ NOT NULL,
    version    BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS loans.loans (
    loan_id        UUID PRIMARY KEY,
    patron_id      UUID NOT NULL,
    copy_id        UUID NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at         TIMESTAMPTZ NOT NULL,
    returned_at    TIMESTAMPTZ,
    overdue_days   BIGINT NOT NULL DEFAULT 0,
    damaged        BOOLEAN NOT NULL DEFAULT FALSE,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_loans_active_copy
    ON loans.loans (copy_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_loans_patron_status
    ON loans.loans (patron_id, status);

CREATE TABLE IF NOT EXISTS loans.patron_loans (
    loan_id        UUID PRIMARY KEY,
    patron_id      UUID NOT NULL,
    copy_id        UUID NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at         TIMESTAMPTZ NOT NULL,
    returned_at    TIMESTAMPTZ,
    overdue_days   BIGINT NOT NULL DEFAULT 0,
    damaged        BOOLEAN NOT NULL DEFAULT FALSE,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_loans_patron_checked_out
    ON loans.patron_loans (patron_id, status, checked_out_at DESC, loan_id ASC);

CREATE TABLE IF NOT EXISTS loans.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS loans.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS loans.outbox_offsets;
DROP TABLE IF EXISTS loans.outbox;
DROP TABLE IF EXISTS loans.patron_loans;
DROP TABLE IF EXISTS loans.loans;
DROP TABLE IF EXISTS loans.copy_availability;
DROP TABLE IF EXISTS loans.patron_eligibility;
