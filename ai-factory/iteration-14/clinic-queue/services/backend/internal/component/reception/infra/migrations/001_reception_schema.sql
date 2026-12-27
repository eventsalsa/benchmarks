-- +goose Up
-- Zero-credential reception schema, NOLOGIN roles, default privileges, aggregate tables, and transactional outbox.

CREATE SCHEMA IF NOT EXISTS reception AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA reception FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_rw') THEN
    CREATE ROLE reception_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_ro') THEN
    CREATE ROLE reception_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA reception TO reception_rw, reception_ro;
GRANT reception_rw TO app_rw;
GRANT reception_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA reception
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO reception_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA reception
    GRANT USAGE, SELECT ON SEQUENCES TO reception_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA reception
    GRANT SELECT ON TABLES TO reception_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_worker') THEN
    GRANT reception_rw TO reception_worker;
  END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS reception.patients (
    patient_id UUID PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('active', 'erased')),
    version BIGINT NOT NULL CHECK (version > 0),
    full_name BYTEA,
    date_of_birth BYTEA,
    contact_phone BYTEA,
    contact_email BYTEA,
    contact_phone_bidx TEXT,
    contact_email_bidx TEXT,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_contact_phone_bidx
    ON reception.patients (contact_phone_bidx)
    WHERE contact_phone_bidx IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_patients_contact_email_bidx
    ON reception.patients (contact_email_bidx)
    WHERE contact_email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS reception.queue_day_counters (
    clinic_day DATE PRIMARY KEY,
    last_number BIGINT NOT NULL CHECK (last_number > 0)
);

CREATE TABLE IF NOT EXISTS reception.queue_entries (
    queue_entry_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    clinic_day DATE NOT NULL,
    queue_number BIGINT NOT NULL CHECK (queue_number > 0),
    priority TEXT NOT NULL CHECK (priority IN ('standard', 'urgent')),
    status TEXT NOT NULL CHECK (status IN ('waiting', 'called', 'cancelled', 'no_show')),
    called_by TEXT,
    cancel_reason TEXT,
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    marked_no_show_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0),
    UNIQUE (clinic_day, queue_number)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_queue_entries_active_patient
    ON reception.queue_entries (patient_id)
    WHERE status IN ('waiting', 'called');

CREATE INDEX IF NOT EXISTS idx_queue_entries_waiting_order
    ON reception.queue_entries (status, priority, checked_in_at, queue_number)
    WHERE status = 'waiting';

CREATE INDEX IF NOT EXISTS idx_queue_entries_board
    ON reception.queue_entries (clinic_day, status, checked_in_at, queue_number);

CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id UUID PRIMARY KEY,
    kiosk_id TEXT NOT NULL,
    label TEXT NOT NULL,
    secret_hash BYTEA NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'revoked')),
    expires_at TIMESTAMPTZ NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    last_verified_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0)
);

-- Watermill SQL v4 binary BYTEA transactional outbox (unpartitioned).
CREATE TABLE IF NOT EXISTS reception.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS reception.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA reception TO reception_rw;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA reception TO reception_rw;
GRANT SELECT ON ALL TABLES IN SCHEMA reception TO reception_ro;

-- +goose Down
DROP TABLE IF EXISTS reception.outbox_offsets;
DROP TABLE IF EXISTS reception.outbox;
DROP TABLE IF EXISTS reception.kiosk_credentials;
DROP TABLE IF EXISTS reception.queue_entries;
DROP TABLE IF EXISTS reception.queue_day_counters;
DROP TABLE IF EXISTS reception.patients;
