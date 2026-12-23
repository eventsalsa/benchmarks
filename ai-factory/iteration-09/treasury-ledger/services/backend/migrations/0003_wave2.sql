CREATE SCHEMA IF NOT EXISTS compliance;

CREATE TABLE IF NOT EXISTS compliance.events (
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
CREATE INDEX IF NOT EXISTS idx_compliance_events_stream ON compliance.events (stream_type, stream_id, stream_version);
CREATE INDEX IF NOT EXISTS idx_compliance_events_event_type ON compliance.events (event_type, global_position);
CREATE INDEX IF NOT EXISTS idx_compliance_events_trace ON compliance.events (trace_id) WHERE trace_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_compliance_events_stream_type_position ON compliance.events (stream_type, global_position);
CREATE INDEX IF NOT EXISTS idx_compliance_events_transaction_position ON compliance.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS compliance.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);
CREATE INDEX IF NOT EXISTS idx_compliance_stream_heads_updated ON compliance.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS compliance.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
);

CREATE TABLE IF NOT EXISTS compliance.compliance_reviews (
    transfer_id TEXT PRIMARY KEY,
    customer_id TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    threshold_minor BIGINT NOT NULL,
    status TEXT NOT NULL,
    reason TEXT,
    reviewer_id TEXT,
    settled_at TIMESTAMPTZ NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL,
    decided_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT compliance_reviews_amount_positive CHECK (amount_minor > 0),
    CONSTRAINT compliance_reviews_threshold_positive CHECK (threshold_minor > 0),
    CONSTRAINT compliance_reviews_status_valid CHECK (status IN ('pending', 'approved', 'rejected'))
);
CREATE INDEX IF NOT EXISTS idx_compliance_reviews_status ON compliance.compliance_reviews (status, requested_at DESC);

CREATE TABLE IF NOT EXISTS messaging.messages_transfers_integration_transfer_settled_v2 (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);
CREATE TABLE IF NOT EXISTS messaging.offsets_transfers_integration_transfer_settled_v2 (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);
