-- +goose Up
CREATE SCHEMA IF NOT EXISTS reception;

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

CREATE INDEX IF NOT EXISTS idx_reception_events_stream
    ON reception.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_reception_events_event_type
    ON reception.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_reception_events_trace
    ON reception.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_reception_events_stream_type_position
    ON reception.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_reception_events_transaction_position
    ON reception.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS reception.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_reception_stream_heads_updated
    ON reception.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS reception.snapshots (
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

CREATE TABLE IF NOT EXISTS reception.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_reception_consumer_instances_heartbeat
    ON reception.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS reception.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES reception.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_reception_consumer_assignments_instance
    ON reception.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS reception.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS reception.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES reception.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Inline projection: patient_profiles (encrypted PII ciphertext + nullable HMAC blind index)
CREATE TABLE IF NOT EXISTS reception.patient_profiles (
    patient_id UUID PRIMARY KEY,
    full_name_ct BYTEA,
    email_ct BYTEA,
    phone_ct BYTEA,
    email_bidx TEXT,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_reception_patient_profiles_email_bidx
    ON reception.patient_profiles (email_bidx)
    WHERE email_bidx IS NOT NULL;

-- Inline projection: queue_board (zero PII)
CREATE TABLE IF NOT EXISTS reception.queue_board (
    queue_date TEXT NOT NULL,
    ticket_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    sequence_number BIGINT NOT NULL,
    status TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    no_show_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 0,
    PRIMARY KEY (queue_date, ticket_id)
);

CREATE INDEX IF NOT EXISTS idx_reception_queue_board_order
    ON reception.queue_board (queue_date, sequence_number);

-- Inline projection: kiosk_credentials (hashed token only, zero plaintext tokens)
CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    token_hash TEXT NOT NULL,
    status TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    version BIGINT NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_reception_kiosk_credentials_patient
    ON reception.kiosk_credentials (patient_id, status);

-- +goose Down
DROP TABLE IF EXISTS reception.kiosk_credentials;
DROP TABLE IF EXISTS reception.queue_board;
DROP TABLE IF EXISTS reception.patient_profiles;
DROP TABLE IF EXISTS reception.consumer_leader_leases;
DROP TABLE IF EXISTS reception.consumer_checkpoints;
DROP TABLE IF EXISTS reception.consumer_assignments;
DROP TABLE IF EXISTS reception.consumer_instances;
DROP TABLE IF EXISTS reception.snapshots;
DROP TABLE IF EXISTS reception.stream_heads;
DROP TABLE IF EXISTS reception.events;
