CREATE TABLE IF NOT EXISTS consultation.consultation_patient_directory (
    patient_id TEXT PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('registered', 'erased')),
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS consultation.consultation_summaries (
    consultation_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    clinician_id TEXT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS consultation_summaries_patient_idx
    ON consultation.consultation_summaries (patient_id, recorded_at);
