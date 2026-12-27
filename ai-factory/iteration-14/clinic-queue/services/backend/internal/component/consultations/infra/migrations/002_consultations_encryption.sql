-- +goose Up
CREATE TABLE IF NOT EXISTS "consultations"."encryption_keys" (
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

CREATE UNIQUE INDEX IF NOT EXISTS "idx_consultations_encryption_keys_active"
    ON "consultations"."encryption_keys"(scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS "idx_consultations_encryption_keys_kek_id"
    ON "consultations"."encryption_keys"(kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS "consultations"."encryption_keys_tombstones" (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> '')
);

GRANT SELECT, INSERT, UPDATE, DELETE ON consultations.encryption_keys, consultations.encryption_keys_tombstones TO consultations_rw;
GRANT SELECT ON consultations.encryption_keys, consultations.encryption_keys_tombstones TO consultations_ro;

-- +goose Down
DROP TABLE IF EXISTS "consultations"."encryption_keys_tombstones";
DROP TABLE IF EXISTS "consultations"."encryption_keys";
