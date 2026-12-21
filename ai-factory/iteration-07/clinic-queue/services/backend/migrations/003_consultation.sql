CREATE TABLE IF NOT EXISTS consultation.events (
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

CREATE INDEX IF NOT EXISTS idx_events_stream
    ON consultation.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_events_event_type
    ON consultation.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_trace
    ON consultation.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_events_stream_type_position
    ON consultation.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_transaction_position
    ON consultation.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS consultation.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated
    ON consultation.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS consultation.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
);

CREATE TABLE IF NOT EXISTS consultation.consultation_summaries (
    consultation_id TEXT PRIMARY KEY,
    entry_id TEXT NOT NULL,
    patient_id TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    clinician_id TEXT NOT NULL DEFAULT '',
    billing_ref_ciphertext TEXT NOT NULL DEFAULT '',
    note_count INT NOT NULL DEFAULT 0,
    outcome TEXT NOT NULL DEFAULT '',
    opened_at TEXT NOT NULL DEFAULT '',
    started_at TEXT NOT NULL DEFAULT '',
    completed_at TEXT NOT NULL DEFAULT '',
    erased_at TEXT NOT NULL DEFAULT '',
    redacted BOOLEAN NOT NULL DEFAULT FALSE,
    stream_version BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_consultation_summaries_patient
    ON consultation.consultation_summaries (patient_id);
