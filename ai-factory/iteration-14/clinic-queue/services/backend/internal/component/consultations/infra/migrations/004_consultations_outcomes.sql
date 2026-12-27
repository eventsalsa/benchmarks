-- +goose Up
-- Historical outcome retention table (specs/consultations/domain.md Rule 6).
CREATE TABLE IF NOT EXISTS consultations.consultation_outcomes (
    outcome_id UUID PRIMARY KEY,
    consultation_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    clinician_id TEXT NOT NULL,
    outcome_code TEXT NOT NULL,
    outcome_summary BYTEA,
    redacted BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_consultation_outcomes_consultation
    ON consultations.consultation_outcomes (consultation_id, recorded_at ASC, outcome_id ASC);

CREATE INDEX IF NOT EXISTS idx_consultation_outcomes_patient
    ON consultations.consultation_outcomes (patient_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON consultations.consultation_outcomes TO consultations_rw;
GRANT SELECT ON consultations.consultation_outcomes TO consultations_ro;

-- +goose Down
DROP TABLE IF EXISTS consultations.consultation_outcomes;
