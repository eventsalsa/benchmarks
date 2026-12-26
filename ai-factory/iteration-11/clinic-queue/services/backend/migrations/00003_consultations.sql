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

CREATE TABLE IF NOT EXISTS consultations.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES consultations.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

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

CREATE TABLE IF NOT EXISTS consultations.outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL DEFAULT pg_current_xact_id(),
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS consultations.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- Inline read model: consultations_summary (notes stored encrypted at rest; scrubbed on erasure).
CREATE TABLE IF NOT EXISTS consultations.consultations_summary (
    consultation_id UUID PRIMARY KEY,
    entry_id UUID NOT NULL UNIQUE,
    patient_id UUID NOT NULL,
    room TEXT NOT NULL,
    status TEXT NOT NULL,
    clinician_id TEXT NOT NULL DEFAULT '',
    notes_enc BYTEA,
    outcome TEXT NOT NULL DEFAULT '',
    patient_data_erased BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL DEFAULT 0,
    prepared_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    erased_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_consultations_summary_patient
    ON consultations.consultations_summary (patient_id);

-- Inline read model: patient_consultation_index (supports GDPR erasure fan-out).
CREATE TABLE IF NOT EXISTS consultations.patient_consultation_index (
    patient_id UUID NOT NULL,
    consultation_id UUID NOT NULL,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (patient_id, consultation_id)
);

-- +goose Down
DROP SCHEMA IF EXISTS consultations CASCADE;
