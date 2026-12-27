-- +goose Up
-- Additive Release 2 schema: consultation triage priority, referral fields (referral_notes encrypted BYTEA),
-- and transactional SQL outbox for consultations.integration.referral_requested.v1.

ALTER TABLE consultations.consultations
    ADD COLUMN IF NOT EXISTS triage_priority TEXT,
    ADD COLUMN IF NOT EXISTS referral_specialty TEXT,
    ADD COLUMN IF NOT EXISTS referral_notes BYTEA;

-- Watermill SQL v4 binary BYTEA transactional outbox (unpartitioned).
CREATE TABLE IF NOT EXISTS consultations.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS consultations.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON consultations.outbox, consultations.outbox_offsets TO consultations_rw;
GRANT USAGE, SELECT ON SEQUENCE consultations.outbox_offset_seq TO consultations_rw;
GRANT SELECT ON consultations.outbox, consultations.outbox_offsets TO consultations_ro;

-- +goose Down
DROP TABLE IF EXISTS consultations.outbox_offsets;
DROP TABLE IF EXISTS consultations.outbox;

ALTER TABLE consultations.consultations
    DROP COLUMN IF EXISTS referral_notes,
    DROP COLUMN IF EXISTS referral_specialty,
    DROP COLUMN IF EXISTS triage_priority;
