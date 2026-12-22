-- Expenses event store, snapshots, consumer coordination, and inline summary projection.

CREATE TABLE IF NOT EXISTS expenses.events (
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

CREATE INDEX IF NOT EXISTS idx_expenses_events_stream
    ON expenses.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_expenses_events_event_type
    ON expenses.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_expenses_events_trace
    ON expenses.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_expenses_events_stream_type_position
    ON expenses.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_expenses_events_transaction_position
    ON expenses.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS expenses.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_expenses_stream_heads_updated
    ON expenses.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS expenses.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
);

CREATE TABLE IF NOT EXISTS expenses.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_expenses_consumer_instances_heartbeat
    ON expenses.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS expenses.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES expenses.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_expenses_consumer_assignments_instance
    ON expenses.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS expenses.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS expenses.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES expenses.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS expenses.expense_summaries (
    expense_id TEXT PRIMARY KEY,
    submitter_id TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    description TEXT NOT NULL,
    status TEXT NOT NULL,
    approver_id TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    receipt_ids TEXT[] NOT NULL DEFAULT '{}',
    version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
