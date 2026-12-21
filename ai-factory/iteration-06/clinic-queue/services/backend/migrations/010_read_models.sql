CREATE TABLE IF NOT EXISTS reception.patients (
    patient_id UUID PRIMARY KEY,
    full_name_enc BYTEA NOT NULL,
    email_enc BYTEA NOT NULL,
    phone_enc BYTEA NOT NULL,
    email_bidx BYTEA UNIQUE,
    phone_bidx BYTEA UNIQUE,
    version BIGINT NOT NULL,
    registered_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS reception.clinic_queue_entries (
    clinic_id UUID NOT NULL,
    visit_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    status TEXT NOT NULL,
    room TEXT,
    position BIGINT NOT NULL,
    version BIGINT NOT NULL,
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    PRIMARY KEY (clinic_id, visit_id)
);

CREATE TABLE IF NOT EXISTS consultation.consultations (
    consultation_id UUID PRIMARY KEY,
    visit_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    clinic_id UUID NOT NULL,
    room TEXT NOT NULL,
    status TEXT NOT NULL,
    notes_enc BYTEA,
    notes_key_version INT,
    version BIGINT NOT NULL,
    opened_at TIMESTAMPTZ NOT NULL,
    notes_recorded_at TIMESTAMPTZ
);
