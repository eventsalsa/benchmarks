-- +goose Up
-- Dead-Letter Queue Infrastructure Migration (generated via eventsalsa.dev/dlq/cmd/migrate-gen)

CREATE TABLE IF NOT EXISTS consultations.dlq_entries (
    id UUID PRIMARY KEY,
    queue TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT '',
    original_id TEXT NOT NULL DEFAULT '',
    parent_id UUID,
    idempotency_key TEXT,
    subject_id TEXT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'redriving')),
    error_class TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    redrive_attempts INT NOT NULL DEFAULT 0 CHECK (redrive_attempts >= 0),
    last_redrive_error TEXT,
    payload BYTEA,
    payload_scrubbed_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    leased_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_consultations_dlq_entries_queue_idempotency
    ON consultations.dlq_entries (queue, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_consultations_dlq_entries_queue_status_created
    ON consultations.dlq_entries (queue, status, created_at, id);

CREATE INDEX IF NOT EXISTS idx_consultations_dlq_entries_subject_payload
    ON consultations.dlq_entries (subject_id)
    WHERE subject_id IS NOT NULL AND payload IS NOT NULL;

CREATE TABLE IF NOT EXISTS consultations.dlq_archive (
    id UUID NOT NULL,
    queue TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT '',
    original_id TEXT NOT NULL DEFAULT '',
    parent_id UUID,
    idempotency_key TEXT,
    subject_id TEXT,
    error_class TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    redrive_attempts INT NOT NULL DEFAULT 0 CHECK (redrive_attempts >= 0),
    last_redrive_error TEXT,
    payload BYTEA,
    payload_scrubbed_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    outcome TEXT NOT NULL CHECK (outcome IN ('redriven', 'resolved', 'discarded')),
    actor TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    archived_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    original_created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS idx_consultations_dlq_archive_queue_outcome_archived
    ON consultations.dlq_archive (queue, outcome, archived_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_consultations_dlq_archive_subject_payload
    ON consultations.dlq_archive (subject_id, archived_at)
    WHERE subject_id IS NOT NULL AND payload IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_consultations_dlq_archive_archived_at
    ON consultations.dlq_archive (archived_at, id);

GRANT SELECT, INSERT, UPDATE, DELETE ON consultations.dlq_entries, consultations.dlq_archive TO consultations_rw;
GRANT SELECT ON consultations.dlq_entries, consultations.dlq_archive TO consultations_ro;

-- +goose Down
DROP TABLE IF EXISTS consultations.dlq_archive;
DROP TABLE IF EXISTS consultations.dlq_entries;
