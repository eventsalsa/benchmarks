CREATE SCHEMA IF NOT EXISTS lending;

CREATE TABLE IF NOT EXISTS lending.loan_copies (
    copy_id TEXT PRIMARY KEY,
    version BIGINT NOT NULL,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL,
    active_loan_id TEXT,
    borrower_id TEXT,
    last_returned_loan_id TEXT,
    last_return_condition TEXT,
    quarantine_reason TEXT,
    cataloged_by TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS lending.catalog_copies (
    copy_id TEXT PRIMARY KEY,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL,
    active_loan_id TEXT,
    borrower_id TEXT,
    last_return_condition TEXT,
    quarantine_reason TEXT,
    cataloged_by TEXT NOT NULL,
    version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- Exact DDL produced by watermill-sql/v4 DefaultPostgreSQLSchema and
-- DefaultPostgreSQLOffsetsAdapter for the "watermill_outbox" topic.
CREATE TABLE IF NOT EXISTS "watermill_watermill_outbox" (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" JSON DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS "watermill_offsets_watermill_outbox" (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);
