-- +goose Up
CREATE SCHEMA IF NOT EXISTS ledger;

CREATE TABLE IF NOT EXISTS ledger.events (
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

CREATE INDEX IF NOT EXISTS idx_ledger_events_stream
    ON ledger.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_ledger_events_event_type
    ON ledger.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_ledger_events_trace
    ON ledger.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_ledger_events_stream_type_position
    ON ledger.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_ledger_events_transaction_position
    ON ledger.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS ledger.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_ledger_stream_heads_updated
    ON ledger.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS ledger.snapshots (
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

CREATE TABLE IF NOT EXISTS ledger.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ledger_consumer_instances_heartbeat
    ON ledger.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS ledger.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES ledger.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ledger_consumer_assignments_instance
    ON ledger.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS ledger.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ledger.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES ledger.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Inline read model: stores only masked account_last4, never plaintext banking numbers.
CREATE TABLE IF NOT EXISTS ledger.account_balances (
    account_id TEXT PRIMARY KEY,
    owner_name TEXT NOT NULL,
    currency TEXT NOT NULL,
    account_last4 TEXT NOT NULL,
    balance_cents BIGINT NOT NULL DEFAULT 0,
    opened_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL
);

-- Inline read model: balanced debit (-amount_cents) and credit (+amount_cents) legs.
CREATE TABLE IF NOT EXISTS ledger.ledger_entries (
    entry_id TEXT NOT NULL,
    transfer_id TEXT NOT NULL,
    account_id TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('debit', 'credit')),
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    posted_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (entry_id, direction)
);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_account_id
    ON ledger.ledger_entries (account_id, posted_at);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_transfer_id
    ON ledger.ledger_entries (transfer_id);

-- +goose Down
DROP TABLE IF EXISTS ledger.ledger_entries;
DROP TABLE IF EXISTS ledger.account_balances;
DROP TABLE IF EXISTS ledger.consumer_leader_leases;
DROP TABLE IF EXISTS ledger.consumer_checkpoints;
DROP TABLE IF EXISTS ledger.consumer_assignments;
DROP TABLE IF EXISTS ledger.consumer_instances;
DROP TABLE IF EXISTS ledger.snapshots;
DROP TABLE IF EXISTS ledger.stream_heads;
DROP TABLE IF EXISTS ledger.events;
DROP SCHEMA IF EXISTS ledger;
