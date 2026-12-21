CREATE TABLE IF NOT EXISTS consultation.follow_up_schedule (
    follow_up_id TEXT PRIMARY KEY,
    consultation_id TEXT NOT NULL,
    patient_id TEXT NOT NULL,
    scheduled_for TEXT NOT NULL DEFAULT '',
    instructions_ciphertext TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    reason_code TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_follow_up_schedule_patient
    ON consultation.follow_up_schedule (patient_id);
