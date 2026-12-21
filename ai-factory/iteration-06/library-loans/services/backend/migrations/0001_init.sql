CREATE SCHEMA IF NOT EXISTS lending;

CREATE TABLE IF NOT EXISTS lending.copies (
    copy_id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    isbn TEXT NOT NULL,
    status TEXT NOT NULL,
    active_loan_id TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS lending.loans (
    copy_id TEXT NOT NULL REFERENCES lending.copies(copy_id) ON DELETE CASCADE,
    loan_id TEXT NOT NULL,
    patron_id TEXT NOT NULL,
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    PRIMARY KEY (copy_id, loan_id)
);

CREATE TABLE IF NOT EXISTS lending.catalog_views (
    copy_id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    isbn TEXT NOT NULL,
    status TEXT NOT NULL,
    active_loan_id TEXT NOT NULL DEFAULT '',
    active_patron_id TEXT NOT NULL DEFAULT '',
    due_at TIMESTAMPTZ,
    last_returned_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL,
    last_version BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS lending.late_fees (
    loan_id TEXT PRIMARY KEY,
    copy_id TEXT NOT NULL,
    patron_id TEXT NOT NULL,
    days_overdue BIGINT NOT NULL,
    amount_cents BIGINT NOT NULL,
    assessed_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS lending.watermill_outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" JSON DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS lending.watermill_offsets_lending_outbox (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);
