-- +goose Up
CREATE SCHEMA IF NOT EXISTS transfers;

CREATE TABLE IF NOT EXISTS transfers.events (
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

CREATE INDEX IF NOT EXISTS idx_transfers_events_stream
    ON transfers.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_transfers_events_event_type
    ON transfers.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_transfers_events_trace
    ON transfers.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_transfers_events_stream_type_position
    ON transfers.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_transfers_events_transaction_position
    ON transfers.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS transfers.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_transfers_stream_heads_updated
    ON transfers.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS transfers.snapshots (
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

CREATE TABLE IF NOT EXISTS transfers.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transfers_consumer_instances_heartbeat
    ON transfers.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS transfers.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES transfers.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_transfers_consumer_assignments_instance
    ON transfers.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS transfers.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS transfers.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES transfers.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Inline read model: stores only masked account_last4, never plaintext banking numbers.
CREATE TABLE IF NOT EXISTS transfers.transfer_views (
    transfer_id TEXT PRIMARY KEY,
    source_account_id TEXT NOT NULL,
    destination_account_id TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    account_last4 TEXT NOT NULL,
    external_reference TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL,
    provider_event_id TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    initiated_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS transfers.transfer_views;
DROP TABLE IF EXISTS transfers.consumer_leader_leases;
DROP TABLE IF EXISTS transfers.consumer_checkpoints;
DROP TABLE IF EXISTS transfers.consumer_assignments;
DROP TABLE IF EXISTS transfers.consumer_instances;
DROP TABLE IF EXISTS transfers.snapshots;
DROP TABLE IF EXISTS transfers.stream_heads;
DROP TABLE IF EXISTS transfers.events;
DROP SCHEMA IF EXISTS transfers;
