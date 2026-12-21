-- Payouts bounded context schema: event store, consumer coordination, and read model.

CREATE SCHEMA IF NOT EXISTS payouts;

CREATE SEQUENCE IF NOT EXISTS payouts.events_global_position_seq;

CREATE TABLE IF NOT EXISTS payouts.events (
    global_position BIGINT NOT NULL DEFAULT nextval('payouts.events_global_position_seq'),
    transaction_id xid8 NOT NULL DEFAULT pg_current_xact_id(),
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    event_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    event_version INT NOT NULL DEFAULT 1,
    payload BYTEA NOT NULL,
    trace_id TEXT,
    causation_id TEXT,
    metadata JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (global_position)
) PARTITION BY RANGE (global_position);

CREATE TABLE IF NOT EXISTS payouts.events_p0000000001_p0100000000 PARTITION OF payouts.events
    FOR VALUES FROM (1) TO (10000001);

CREATE TABLE IF NOT EXISTS payouts.events_p0100000001_p0200000000 PARTITION OF payouts.events
    FOR VALUES FROM (10000001) TO (20000001);

CREATE TABLE IF NOT EXISTS payouts.events_p0200000001_p0300000000 PARTITION OF payouts.events
    FOR VALUES FROM (20000001) TO (30000001);

CREATE TABLE IF NOT EXISTS payouts.events_p0300000001_p0400000000 PARTITION OF payouts.events
    FOR VALUES FROM (30000001) TO (40000001);

CREATE TABLE IF NOT EXISTS payouts.events_default PARTITION OF payouts.events DEFAULT;

CREATE INDEX IF NOT EXISTS idx_events_stream
    ON payouts.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_events_event_type
    ON payouts.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_trace
    ON payouts.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_events_stream_type_position
    ON payouts.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_transaction_position
    ON payouts.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS payouts.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated
    ON payouts.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS payouts.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_instances_heartbeat
    ON payouts.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS payouts.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES payouts.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_assignments_instance
    ON payouts.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS payouts.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS payouts.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES payouts.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS payouts.payout_ledger (
    payout_id TEXT PRIMARY KEY,
    expense_id TEXT NOT NULL,
    employee_id TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL,
    gateway_ref TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    queued_at TEXT NOT NULL DEFAULT '',
    executed_at TEXT NOT NULL DEFAULT '',
    failed_at TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS payouts.consumer_dead_letters (
    id BIGSERIAL PRIMARY KEY,
    handler_name TEXT NOT NULL,
    event_id UUID NOT NULL,
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    event_type TEXT NOT NULL,
    error TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
