-- +goose Up
CREATE SCHEMA IF NOT EXISTS catalog;

CREATE TABLE IF NOT EXISTS catalog.books (
    book_id UUID PRIMARY KEY,
    isbn TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    version BIGINT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS catalog.copies (
    copy_id UUID PRIMARY KEY,
    book_id UUID NOT NULL REFERENCES catalog.books(book_id),
    barcode TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL,
    added_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS catalog.catalog_inventory (
    copy_id UUID PRIMARY KEY,
    book_id UUID NOT NULL,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    barcode TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    reason TEXT NOT NULL DEFAULT '',
    added_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS catalog.catalog_inventory;
DROP TABLE IF EXISTS catalog.copies;
DROP TABLE IF EXISTS catalog.books;
DROP SCHEMA IF EXISTS catalog;
