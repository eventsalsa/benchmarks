-- +goose Up
CREATE SCHEMA IF NOT EXISTS reception;

CREATE SEQUENCE IF NOT EXISTS reception.queue_ticket_seq START 1;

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

CREATE TABLE IF NOT EXISTS reception.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES reception.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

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

CREATE TABLE IF NOT EXISTS reception.outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL DEFAULT pg_current_xact_id(),
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS reception.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

-- Inline read model: patients (PII stored encrypted at rest; nullable blind index cleared on erasure).
CREATE TABLE IF NOT EXISTS reception.patients (
    patient_id UUID PRIMARY KEY,
    version BIGINT NOT NULL DEFAULT 0,
    full_name_enc BYTEA,
    email_enc BYTEA,
    phone_enc BYTEA,
    date_of_birth_enc BYTEA,
    email_bidx TEXT UNIQUE,
    erased BOOLEAN NOT NULL DEFAULT FALSE,
    erasure_reason TEXT NOT NULL DEFAULT '',
    registered_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ
);

-- Inline read model: kiosk_credentials (SHA-256 hash only; never raw secret).
CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL,
    version BIGINT NOT NULL DEFAULT 0,
    issued_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    verified_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_reception_kiosk_credentials_patient
    ON reception.kiosk_credentials (patient_id);

-- Inline read model: queue_entries (reason_for_visit stored encrypted at rest; scrubbed on erasure).
CREATE TABLE IF NOT EXISTS reception.queue_entries (
    entry_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    ticket_number BIGINT NOT NULL UNIQUE,
    status TEXT NOT NULL,
    room TEXT NOT NULL DEFAULT '',
    reason_for_visit_enc BYTEA,
    cancellation_reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 0,
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    no_show_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_reception_queue_active_patient
    ON reception.queue_entries (patient_id)
    WHERE status IN ('waiting', 'called');

CREATE INDEX IF NOT EXISTS idx_reception_queue_status_ticket
    ON reception.queue_entries (status, ticket_number);

-- +goose Down
DROP SCHEMA IF EXISTS reception CASCADE;
