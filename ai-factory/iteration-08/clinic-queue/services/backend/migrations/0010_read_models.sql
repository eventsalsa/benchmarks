CREATE SCHEMA IF NOT EXISTS reception;
CREATE SCHEMA IF NOT EXISTS consultation;

CREATE TABLE IF NOT EXISTS reception.patients (
    patient_id TEXT PRIMARY KEY,
    full_name_cipher TEXT NOT NULL DEFAULT '',
    contact_info_cipher TEXT NOT NULL DEFAULT '',
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS reception.patient_blind_index (
    patient_id TEXT PRIMARY KEY REFERENCES reception.patients(patient_id) ON DELETE CASCADE,
    contact_bidx TEXT NULL UNIQUE,
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS reception.queue_entries (
    queue_entry_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    display_name_cipher TEXT NOT NULL DEFAULT '',
    reason_cipher TEXT NOT NULL DEFAULT '',
    room TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'checked_in',
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_queue_entries_patient_id
    ON reception.queue_entries (patient_id);

CREATE TABLE IF NOT EXISTS consultation.consultations (
    consultation_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    patient_display_name_cipher TEXT NOT NULL DEFAULT '',
    notes_cipher JSONB NOT NULL DEFAULT '[]'::jsonb,
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consultations_patient_id
    ON consultation.consultations (patient_id);
