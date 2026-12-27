-- +goose Up
CREATE TABLE IF NOT EXISTS reception.patient_directory (
    patient_id UUID PRIMARY KEY,
    full_name_ct TEXT,
    email_ct TEXT,
    phone_ct TEXT,
    date_of_birth_ct TEXT,
    email_bidx TEXT,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patient_directory_email_bidx
    ON reception.patient_directory (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS reception.queue_board (
    entry_id UUID PRIMARY KEY,
    queue_id TEXT NOT NULL,
    patient_id UUID NOT NULL,
    ticket_number TEXT NOT NULL,
    priority TEXT NOT NULL,
    status TEXT NOT NULL,
    room_code TEXT,
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_queue_board_queue_status
    ON reception.queue_board (queue_id, status, checked_in_at, entry_id);

CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    verifier_hash TEXT NOT NULL,
    status TEXT NOT NULL,
    failed_attempts BIGINT NOT NULL DEFAULT 0,
    revoked_reason TEXT,
    expires_at TIMESTAMPTZ NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_kiosk_credentials_patient_active
    ON reception.kiosk_credentials (patient_id)
    WHERE status = 'active';

-- +goose Down
DROP TABLE IF EXISTS reception.kiosk_credentials;
DROP TABLE IF EXISTS reception.queue_board;
DROP TABLE IF EXISTS reception.patient_directory;
