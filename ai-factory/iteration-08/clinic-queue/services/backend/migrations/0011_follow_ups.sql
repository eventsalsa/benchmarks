CREATE TABLE IF NOT EXISTS consultation.follow_ups (
    follow_up_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    consultation_id TEXT NOT NULL,
    reason_cipher TEXT NOT NULL DEFAULT '',
    scheduled_for TIMESTAMPTZ NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL DEFAULT 'scheduled',
    version BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_follow_ups_patient_id
    ON consultation.follow_ups (patient_id);
