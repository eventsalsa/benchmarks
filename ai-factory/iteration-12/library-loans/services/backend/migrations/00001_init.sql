-- +goose Up
CREATE SCHEMA IF NOT EXISTS infrastructure;
CREATE SCHEMA IF NOT EXISTS patrons;
CREATE SCHEMA IF NOT EXISTS catalog;
CREATE SCHEMA IF NOT EXISTS lending;
CREATE SCHEMA IF NOT EXISTS fines;
CREATE SCHEMA IF NOT EXISTS audit;

-- Envelope encryption keystore + tombstones (eventsalsa.dev/encryption/postgres)
CREATE TABLE IF NOT EXISTS infrastructure.encryption_keys (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    key_version INT NOT NULL,
    encrypted_dek BYTEA NOT NULL,
    kek_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    PRIMARY KEY (scope, scope_id, key_version),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> ''),
    CONSTRAINT key_version_positive CHECK (key_version > 0),
    CONSTRAINT encrypted_dek_not_empty CHECK (length(encrypted_dek) > 0),
    CONSTRAINT kek_id_not_empty CHECK (kek_id <> ''),
    CONSTRAINT revoked_after_created CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_encryption_keys_active
    ON infrastructure.encryption_keys (scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_encryption_keys_kek_id
    ON infrastructure.encryption_keys (kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS infrastructure.encryption_keys_tombstones (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> '')
);

-- Watermill SQL outbox (BYTEA payload, unpartitioned v1)
CREATE TABLE IF NOT EXISTS infrastructure.outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS infrastructure.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- Durable poison / DLQ storage (BYTEA raw payload, never JSONB)
CREATE TABLE IF NOT EXISTS infrastructure.poison_messages (
    id BIGSERIAL PRIMARY KEY,
    source_topic TEXT NOT NULL,
    message_uuid TEXT NOT NULL,
    payload BYTEA,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Patrons bounded context
CREATE TABLE IF NOT EXISTS patrons.patrons (
    patron_id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL,
    email_ciphertext TEXT,
    phone_ciphertext TEXT,
    address_ciphertext TEXT,
    email_bidx TEXT,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_email_bidx
    ON patrons.patrons (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS patrons.patron_directory (
    patron_id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL,
    email_ciphertext TEXT,
    phone_ciphertext TEXT,
    address_ciphertext TEXT,
    email_bidx TEXT,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ
);

-- Catalog bounded context
CREATE TABLE IF NOT EXISTS catalog.books (
    book_id TEXT PRIMARY KEY,
    isbn TEXT NOT NULL UNIQUE,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS catalog.copies (
    copy_id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL REFERENCES catalog.books(book_id),
    barcode TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL CHECK (status IN ('available', 'checked_out', 'quarantined', 'retired')),
    quarantine_reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS catalog.catalog_inventory (
    copy_id TEXT PRIMARY KEY,
    book_id TEXT NOT NULL,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    barcode TEXT NOT NULL,
    status TEXT NOT NULL,
    quarantine_reason TEXT NOT NULL DEFAULT ''
);

-- Lending bounded context
CREATE TABLE IF NOT EXISTS lending.loans (
    loan_id TEXT PRIMARY KEY,
    patron_id TEXT NOT NULL,
    copy_id TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    damaged BOOLEAN NOT NULL DEFAULT FALSE,
    overdue_days BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_loans_active_copy
    ON lending.loans (copy_id)
    WHERE status = 'active';

CREATE TABLE IF NOT EXISTS lending.patron_loans (
    loan_id TEXT PRIMARY KEY,
    patron_id TEXT NOT NULL,
    copy_id TEXT NOT NULL,
    status TEXT NOT NULL,
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    damaged BOOLEAN NOT NULL DEFAULT FALSE,
    overdue_days BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_patron_loans_patron_id
    ON lending.patron_loans (patron_id, checked_out_at DESC);

-- Fines bounded context
CREATE TABLE IF NOT EXISTS fines.fines (
    fine_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE,
    patron_id TEXT NOT NULL,
    overdue_days BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    status TEXT NOT NULL CHECK (status IN ('outstanding', 'paid')),
    assessed_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS fines.patron_fines (
    fine_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE,
    patron_id TEXT NOT NULL,
    overdue_days BIGINT NOT NULL,
    amount_cents BIGINT NOT NULL,
    status TEXT NOT NULL,
    assessed_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_patron_fines_patron_id
    ON fines.patron_fines (patron_id, assessed_at DESC);

-- Audit bounded context
CREATE TABLE IF NOT EXISTS audit.audit_entries (
    entry_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE,
    patron_id TEXT NOT NULL,
    copy_id TEXT NOT NULL,
    returned_at TIMESTAMPTZ NOT NULL,
    damaged BOOLEAN NOT NULL,
    overdue_days BIGINT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS audit.audit_records (
    entry_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE,
    patron_id TEXT NOT NULL,
    copy_id TEXT NOT NULL,
    returned_at TIMESTAMPTZ NOT NULL,
    damaged BOOLEAN NOT NULL,
    overdue_days BIGINT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_audit_records_recorded_at
    ON audit.audit_records (recorded_at DESC);

-- +goose Down
DROP SCHEMA IF EXISTS audit CASCADE;
DROP SCHEMA IF EXISTS fines CASCADE;
DROP SCHEMA IF EXISTS lending CASCADE;
DROP SCHEMA IF EXISTS catalog CASCADE;
DROP SCHEMA IF EXISTS patrons CASCADE;
DROP SCHEMA IF EXISTS infrastructure CASCADE;
