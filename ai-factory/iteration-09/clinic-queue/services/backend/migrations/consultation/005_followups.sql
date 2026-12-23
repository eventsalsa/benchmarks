CREATE TABLE IF NOT EXISTS consultation.follow_up_schedule (
    follow_up_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    clinician_id TEXT NOT NULL,
    scheduled_for TIMESTAMPTZ NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS follow_up_schedule_patient_idx
    ON consultation.follow_up_schedule (patient_id, scheduled_for);
