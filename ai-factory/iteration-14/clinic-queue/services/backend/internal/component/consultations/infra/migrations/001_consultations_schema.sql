-- +goose Up
-- Zero-credential consultations schema, NOLOGIN roles, default privileges, and aggregate tables.

CREATE SCHEMA IF NOT EXISTS consultations AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA consultations FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_rw') THEN
    CREATE ROLE consultations_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_ro') THEN
    CREATE ROLE consultations_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA consultations TO consultations_rw, consultations_ro;
GRANT consultations_rw TO app_rw;
GRANT consultations_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO consultations_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT USAGE, SELECT ON SEQUENCES TO consultations_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT SELECT ON TABLES TO consultations_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_worker') THEN
    GRANT consultations_rw TO consultations_worker;
  END IF;
END
$$;
-- +goose StatementEnd

CREATE TABLE IF NOT EXISTS consultations.patient_privacy_records (
    patient_id UUID PRIMARY KEY,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS consultations.consultations (
    consultation_id UUID PRIMARY KEY,
    queue_entry_id UUID NOT NULL UNIQUE,
    patient_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('awaiting_start', 'in_progress', 'completed')),
    called_by TEXT NOT NULL,
    clinician_id TEXT,
    outcome_code TEXT,
    outcome_summary BYTEA,
    called_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_consultations_patient_id
    ON consultations.consultations (patient_id);

CREATE INDEX IF NOT EXISTS idx_consultations_status
    ON consultations.consultations (status, called_at DESC, consultation_id DESC);

CREATE TABLE IF NOT EXISTS consultations.consultation_notes (
    note_id UUID PRIMARY KEY,
    consultation_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    clinician_id TEXT NOT NULL,
    note_text BYTEA,
    redacted BOOLEAN NOT NULL DEFAULT FALSE,
    recorded_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_consultation_notes_consultation
    ON consultations.consultation_notes (consultation_id, recorded_at ASC, note_id ASC);

CREATE INDEX IF NOT EXISTS idx_consultation_notes_patient
    ON consultations.consultation_notes (patient_id);

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA consultations TO consultations_rw;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA consultations TO consultations_rw;
GRANT SELECT ON ALL TABLES IN SCHEMA consultations TO consultations_ro;

-- +goose Down
DROP TABLE IF EXISTS consultations.consultation_notes;
DROP TABLE IF EXISTS consultations.consultations;
DROP TABLE IF EXISTS consultations.patient_privacy_records;
