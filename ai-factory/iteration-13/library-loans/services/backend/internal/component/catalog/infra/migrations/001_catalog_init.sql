-- +goose Up
CREATE TABLE IF NOT EXISTS catalog.books (
    book_id        TEXT PRIMARY KEY,
    isbn           TEXT NOT NULL,
    title          TEXT NOT NULL,
    author         TEXT NOT NULL,
    published_year BIGINT NOT NULL,
    added_at       TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_books_isbn ON catalog.books (isbn);

CREATE TABLE IF NOT EXISTS catalog.book_catalog (
    book_id        TEXT PRIMARY KEY,
    isbn           TEXT NOT NULL,
    title          TEXT NOT NULL,
    author         TEXT NOT NULL,
    published_year BIGINT NOT NULL,
    added_at       TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS catalog.copies (
    copy_id        TEXT PRIMARY KEY,
    book_id        TEXT NOT NULL REFERENCES catalog.books(book_id),
    barcode        TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    status_reason  TEXT NOT NULL DEFAULT '',
    active_loan_id TEXT NOT NULL DEFAULT '',
    added_at       TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_catalog_copies_barcode ON catalog.copies (barcode);

CREATE TABLE IF NOT EXISTS catalog.copy_inventory (
    copy_id        TEXT PRIMARY KEY,
    book_id        TEXT NOT NULL REFERENCES catalog.books(book_id),
    barcode        TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    status_reason  TEXT NOT NULL DEFAULT '',
    active_loan_id TEXT NOT NULL DEFAULT '',
    added_at       TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    version        BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_copy_inventory_book_status
    ON catalog.copy_inventory (book_id, status, copy_id ASC);

CREATE TABLE IF NOT EXISTS catalog.outbox_messages (
    "offset"         BIGSERIAL,
    "uuid"           VARCHAR(36) NOT NULL,
    "created_at"     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload"        BYTEA DEFAULT NULL,
    "metadata"       JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS catalog.outbox_offsets (
    consumer_group                VARCHAR(255) NOT NULL,
    offset_acked                  BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS catalog.outbox_offsets;
DROP TABLE IF EXISTS catalog.outbox_messages;
DROP TABLE IF EXISTS catalog.copy_inventory;
DROP TABLE IF EXISTS catalog.copies;
DROP TABLE IF EXISTS catalog.book_catalog;
DROP TABLE IF EXISTS catalog.books;
