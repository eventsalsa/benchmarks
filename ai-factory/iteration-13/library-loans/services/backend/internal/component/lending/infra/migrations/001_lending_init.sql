-- +goose Up
CREATE TABLE IF NOT EXISTS lending.patron_standings (
    patron_id  TEXT PRIMARY KEY,
    status     TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'closed')),
    updated_at TIMESTAMPTZ NOT NULL,
    version    BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS lending.copy_availability (
    copy_id    TEXT PRIMARY KEY,
    status     TEXT NOT NULL CHECK (status IN ('available', 'unavailable')),
    reason     TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL,
    version    BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS lending.loans (
    loan_id          TEXT PRIMARY KEY,
    patron_id        TEXT NOT NULL,
    copy_id          TEXT NOT NULL,
    status           TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at   TIMESTAMPTZ NOT NULL,
    due_at           TIMESTAMPTZ NOT NULL,
    returned_at      TIMESTAMPTZ,
    return_condition TEXT NOT NULL DEFAULT '',
    overdue_days     BIGINT NOT NULL DEFAULT 0,
    notes            TEXT NOT NULL DEFAULT '',
    version          BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_lending_loans_active_copy
    ON lending.loans (copy_id)
    WHERE status = 'active';

CREATE TABLE IF NOT EXISTS lending.patron_loans (
    loan_id          TEXT PRIMARY KEY,
    patron_id        TEXT NOT NULL,
    copy_id          TEXT NOT NULL,
    status           TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at   TIMESTAMPTZ NOT NULL,
    due_at           TIMESTAMPTZ NOT NULL,
    returned_at      TIMESTAMPTZ,
    return_condition TEXT NOT NULL DEFAULT '',
    overdue_days     BIGINT NOT NULL DEFAULT 0,
    notes            TEXT NOT NULL DEFAULT '',
    version          BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_loans_patron_checked
    ON lending.patron_loans (patron_id, checked_out_at DESC, loan_id ASC);

CREATE TABLE IF NOT EXISTS lending.outbox_messages (
    "offset"         BIGSERIAL,
    "uuid"           VARCHAR(36) NOT NULL,
    "created_at"     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload"        BYTEA DEFAULT NULL,
    "metadata"       JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS lending.outbox_offsets (
    consumer_group                VARCHAR(255) NOT NULL,
    offset_acked                  BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS lending.outbox_offsets;
DROP TABLE IF EXISTS lending.outbox_messages;
DROP TABLE IF EXISTS lending.patron_loans;
DROP TABLE IF EXISTS lending.loans;
DROP TABLE IF EXISTS lending.copy_availability;
DROP TABLE IF EXISTS lending.patron_standings;
