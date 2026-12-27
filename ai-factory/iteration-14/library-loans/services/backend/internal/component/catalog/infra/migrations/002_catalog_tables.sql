-- +goose Up
CREATE TABLE IF NOT EXISTS catalog.copies (
    copy_id         UUID PRIMARY KEY,
    isbn            TEXT NOT NULL,
    title           TEXT NOT NULL,
    author          TEXT NOT NULL,
    branch          TEXT NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    current_loan_id UUID,
    reason          TEXT,
    registered_at   TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL,
    version         BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS catalog.catalog_copies (
    copy_id         UUID PRIMARY KEY,
    isbn            TEXT NOT NULL,
    title           TEXT NOT NULL,
    author          TEXT NOT NULL,
    branch          TEXT NOT NULL,
    status          TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    current_loan_id UUID,
    reason          TEXT,
    registered_at   TIMESTAMPTZ NOT NULL,
    updated_at      TIMESTAMPTZ NOT NULL,
    version         BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_catalog_copies_filters
    ON catalog.catalog_copies (status, branch, isbn, copy_id);

CREATE TABLE IF NOT EXISTS catalog.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS catalog.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS catalog.outbox_offsets;
DROP TABLE IF EXISTS catalog.outbox;
DROP TABLE IF EXISTS catalog.catalog_copies;
DROP TABLE IF EXISTS catalog.copies;
