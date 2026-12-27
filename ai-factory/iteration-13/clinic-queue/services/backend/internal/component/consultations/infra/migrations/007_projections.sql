-- +goose Up
CREATE TABLE IF NOT EXISTS consultations.patient_profiles (
    patient_id UUID PRIMARY KEY,
    full_name_ct TEXT,
    date_of_birth_ct TEXT,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at TIMESTAMPTZ,
    erased_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS consultations.consultation_summaries (
    consultation_id UUID PRIMARY KEY,
    queue_id TEXT NOT NULL,
    entry_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    ticket_number TEXT NOT NULL,
    room_code TEXT NOT NULL,
    clinician_id TEXT,
    status TEXT NOT NULL,
    clinical_notes_ct TEXT,
    outcome_code TEXT,
    outcome_summary_ct TEXT,
    patient_erased BOOLEAN NOT NULL DEFAULT FALSE,
    opened_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    aborted_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL,
    patient_record_version BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_consultation_summaries_patient
    ON consultations.consultation_summaries (patient_id, opened_at DESC, consultation_id DESC);

CREATE INDEX IF NOT EXISTS idx_consultation_summaries_status
    ON consultations.consultation_summaries (status, opened_at DESC, consultation_id DESC);

-- +goose Down
DROP TABLE IF EXISTS consultations.consultation_summaries;
DROP TABLE IF EXISTS consultations.patient_profiles;
