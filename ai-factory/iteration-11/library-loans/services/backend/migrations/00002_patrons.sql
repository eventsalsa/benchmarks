-- +goose Up
CREATE SCHEMA IF NOT EXISTS patrons;

CREATE TABLE IF NOT EXISTS patrons.patrons (
    patron_id UUID PRIMARY KEY,
    full_name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    email_enc BYTEA,
    phone_enc BYTEA,
    address_enc BYTEA,
    email_bidx BYTEA,
    suspension_reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_email_bidx
    ON patrons.patrons (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS patrons.patron_directory (
    patron_id UUID PRIMARY KEY,
    full_name TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    email_enc BYTEA,
    phone_enc BYTEA,
    address_enc BYTEA,
    suspension_reason TEXT NOT NULL DEFAULT '',
    registered_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ
);

-- +goose Down
DROP TABLE IF EXISTS patrons.patron_directory;
DROP TABLE IF EXISTS patrons.patrons;
DROP SCHEMA IF EXISTS patrons;
