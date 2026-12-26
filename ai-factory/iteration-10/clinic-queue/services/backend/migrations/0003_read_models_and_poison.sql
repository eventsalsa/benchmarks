-- +goose Up
CREATE TABLE IF NOT EXISTS reception.patient_directory (
    patient_id UUID PRIMARY KEY,
    full_name_enc BYTEA,
    email_enc BYTEA,
    phone_enc BYTEA,
    date_of_birth_enc BYTEA,
    email_bidx TEXT UNIQUE,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS reception.queue_board (
    entry_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    queue_number TEXT NOT NULL,
    triage_reason_enc BYTEA,
    priority TEXT NOT NULL,
    status TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    consultation_id TEXT NOT NULL DEFAULT '',
    cancel_reason TEXT NOT NULL DEFAULT '',
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_queue_board_patient_id ON reception.queue_board (patient_id);

CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id UUID PRIMARY KEY,
    kiosk_label TEXT NOT NULL,
    secret_material_enc BYTEA NOT NULL,
    key_version INT NOT NULL,
    token_bidx TEXT UNIQUE,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    revoke_reason TEXT NOT NULL DEFAULT '',
    issued_at TIMESTAMPTZ NOT NULL,
    rotated_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS reception.poison_messages (
    id BIGSERIAL PRIMARY KEY,
    source TEXT NOT NULL,
    message_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    reason TEXT NOT NULL,
    payload BYTEA,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS consultation.consultation_records (
    consultation_id UUID PRIMARY KEY,
    entry_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    room TEXT NOT NULL,
    triage_reason_enc BYTEA,
    clinician_id TEXT NOT NULL DEFAULT '',
    clinical_notes_enc BYTEA,
    diagnosis_summary_enc BYTEA,
    status TEXT NOT NULL,
    opened_at TIMESTAMPTZ NOT NULL,
    recorded_at TIMESTAMPTZ,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_consultation_records_patient_id ON consultation.consultation_records (patient_id);
CREATE INDEX IF NOT EXISTS idx_consultation_records_entry_id ON consultation.consultation_records (entry_id);

CREATE TABLE IF NOT EXISTS consultation.poison_messages (
    id BIGSERIAL PRIMARY KEY,
    source TEXT NOT NULL,
    message_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    reason TEXT NOT NULL,
    payload BYTEA,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS consultation.poison_messages;
DROP TABLE IF EXISTS consultation.consultation_records;
DROP TABLE IF EXISTS reception.poison_messages;
DROP TABLE IF EXISTS reception.kiosk_credentials;
DROP TABLE IF EXISTS reception.queue_board;
DROP TABLE IF EXISTS reception.patient_directory;
