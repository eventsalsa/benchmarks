CREATE TABLE IF NOT EXISTS reception.events (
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
    ON reception.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_events_event_type
    ON reception.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_trace
    ON reception.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_events_stream_type_position
    ON reception.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_transaction_position
    ON reception.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS reception.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated
    ON reception.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS reception.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
);

CREATE TABLE IF NOT EXISTS reception.patient_directory (
    patient_id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL DEFAULT '',
    contact_phone TEXT NOT NULL DEFAULT '',
    phone_bidx TEXT UNIQUE,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TEXT NOT NULL DEFAULT '',
    updated_at TEXT NOT NULL DEFAULT '',
    erased_at TEXT NOT NULL DEFAULT '',
    stream_version BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS reception.queue_board (
    entry_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    priority TEXT NOT NULL,
    status TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    reason_code TEXT NOT NULL DEFAULT '',
    checked_in_at TEXT NOT NULL DEFAULT '',
    called_at TEXT NOT NULL DEFAULT '',
    cancelled_at TEXT NOT NULL DEFAULT '',
    marked_at TEXT NOT NULL DEFAULT '',
    stream_version BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS reception.kiosk_tokens (
    kiosk_id TEXT PRIMARY KEY,
    token_envelope TEXT NOT NULL,
    key_version INT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
