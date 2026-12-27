-- +goose Up
CREATE TABLE IF NOT EXISTS patrons.patrons (
    patron_id         TEXT PRIMARY KEY,
    membership_number TEXT NOT NULL,
    full_name         TEXT NOT NULL,
    email_enc         TEXT,
    phone_enc         TEXT,
    address_enc       TEXT,
    email_bidx        TEXT,
    status            TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    suspension_reason TEXT NOT NULL DEFAULT '',
    registered_at     TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    version           BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_membership_active
    ON patrons.patrons (membership_number)
    WHERE status <> 'erased';

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_email_bidx_active
    ON patrons.patrons (email_bidx)
    WHERE status <> 'erased' AND email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS patrons.patron_summaries (
    patron_id         TEXT PRIMARY KEY,
    membership_number TEXT NOT NULL,
    full_name         TEXT NOT NULL,
    email_enc         TEXT,
    phone_enc         TEXT,
    address_enc       TEXT,
    email_bidx        TEXT,
    status            TEXT NOT NULL CHECK (status IN ('active', 'suspended', 'erased')),
    suspension_reason TEXT NOT NULL DEFAULT '',
    registered_at     TIMESTAMPTZ NOT NULL,
    updated_at        TIMESTAMPTZ NOT NULL,
    version           BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_patron_summaries_status_registered
    ON patrons.patron_summaries (status, registered_at DESC, patron_id ASC);

CREATE INDEX IF NOT EXISTS idx_patron_summaries_email_bidx
    ON patrons.patron_summaries (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS patrons.outbox_messages (
    "offset"       BIGSERIAL,
    "uuid"         VARCHAR(36) NOT NULL,
    "created_at"   TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload"      BYTEA DEFAULT NULL,
    "metadata"     JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS patrons.outbox_offsets (
    consumer_group                VARCHAR(255) NOT NULL,
    offset_acked                  BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- +goose Down
DROP TABLE IF EXISTS patrons.outbox_offsets;
DROP TABLE IF EXISTS patrons.outbox_messages;
DROP TABLE IF EXISTS patrons.patron_summaries;
DROP TABLE IF EXISTS patrons.patrons;
