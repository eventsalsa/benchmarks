-- +goose Up
CREATE TABLE IF NOT EXISTS patrons.patrons (
    patron_id         UUID PRIMARY KEY,
    full_name         TEXT NOT NULL,
    email_ciphertext  BYTEA,
    phone_ciphertext  BYTEA,
    address_ciphertext BYTEA,
    email_bidx        TEXT,
    status            TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    suspension_reason TEXT NOT NULL DEFAULT '',
    registered_at     TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    version           BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_email_bidx_active
    ON patrons.patrons (email_bidx)
    WHERE status <> 'erased' AND email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS patrons.patron_profiles (
    patron_id         UUID PRIMARY KEY,
    full_name         TEXT NOT NULL,
    email_ciphertext  BYTEA,
    phone_ciphertext  BYTEA,
    address_ciphertext BYTEA,
    status            TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    suspension_reason TEXT NOT NULL DEFAULT '',
    registered_at     TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    version           BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_profiles_registered_at
    ON patrons.patron_profiles (registered_at DESC, patron_id ASC);

CREATE TABLE IF NOT EXISTS patrons.encryption_keys (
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
    ON patrons.encryption_keys (scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_encryption_keys_kek_id
    ON patrons.encryption_keys (kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS patrons.encryption_keys_tombstones (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> '')
);

CREATE TABLE IF NOT EXISTS patrons.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS patrons.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS patrons.outbox_offsets;
DROP TABLE IF EXISTS patrons.outbox;
DROP TABLE IF EXISTS patrons.encryption_keys_tombstones;
DROP TABLE IF EXISTS patrons.encryption_keys;
DROP TABLE IF EXISTS patrons.patron_profiles;
DROP TABLE IF EXISTS patrons.patrons;
