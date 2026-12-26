-- +goose Up
CREATE SCHEMA IF NOT EXISTS consultations;

CREATE TABLE IF NOT EXISTS consultations.events (
    global_position BIGSERIAL PRIMARY KEY,
    transaction_id xid8 NOT NULL DEFAULT pg_current_xact_id(),
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    event_id UUID NOT NULL UNIQUE,
    event_type TEXT NOT NULL,
    event_version INT NOT NULL DEFAULT 1,
    payload BYTEA NOT NULL,
    trace_id TEXT,
    causation_id TEXT,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (stream_type, stream_id, stream_version)
);

CREATE INDEX IF NOT EXISTS idx_consultations_events_stream
    ON consultations.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_consultations_events_event_type
    ON consultations.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_consultations_events_trace
    ON consultations.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_consultations_events_stream_type_position
    ON consultations.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_consultations_events_transaction_position
    ON consultations.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS consultations.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_consultations_stream_heads_updated
    ON consultations.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS consultations.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version),
    CHECK (stream_version > 0),
    CHECK (schema_version > 0)
);

CREATE TABLE IF NOT EXISTS consultations.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consultations_consumer_instances_heartbeat
    ON consultations.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS consultations.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES consultations.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consultations_consumer_assignments_instance
    ON consultations.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS consultations.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS consultations.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES consultations.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Inline projection: called_tickets (zero PII)
CREATE TABLE IF NOT EXISTS consultations.called_tickets (
    ticket_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    queue_date TEXT NOT NULL,
    called_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 0
);

-- Inline projection: consultation_summaries (notes & summary stored as encrypted ciphertext)
CREATE TABLE IF NOT EXISTS consultations.consultation_summaries (
    consultation_id UUID PRIMARY KEY,
    ticket_id UUID NOT NULL UNIQUE,
    patient_id UUID NOT NULL,
    clinician_id UUID NOT NULL,
    status TEXT NOT NULL,
    notes_ct BYTEA,
    outcome_code TEXT NOT NULL DEFAULT '',
    summary_ct BYTEA,
    patient_erased BOOLEAN NOT NULL DEFAULT FALSE,
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_consultations_summaries_patient
    ON consultations.consultation_summaries (patient_id);

-- +goose Down
DROP TABLE IF EXISTS consultations.consultation_summaries;
DROP TABLE IF EXISTS consultations.called_tickets;
DROP TABLE IF EXISTS consultations.consumer_leader_leases;
DROP TABLE IF EXISTS consultations.consumer_checkpoints;
DROP TABLE IF EXISTS consultations.consumer_assignments;
DROP TABLE IF EXISTS consultations.consumer_instances;
DROP TABLE IF EXISTS consultations.snapshots;
DROP TABLE IF EXISTS consultations.stream_heads;
DROP TABLE IF EXISTS consultations.events;
