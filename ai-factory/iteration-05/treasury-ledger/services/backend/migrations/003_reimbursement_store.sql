-- Event Sourcing Infrastructure Migration (Native RANGE Partitioned)
-- Generated: 2026-12-20T21:19:25+01:00

CREATE SCHEMA IF NOT EXISTS reimbursement;

-- Sequence for global_position across partitions
CREATE SEQUENCE IF NOT EXISTS reimbursement.events_global_position_seq;

-- Partitioned events table by global_position RANGE
CREATE TABLE IF NOT EXISTS reimbursement.events (
    global_position BIGINT NOT NULL DEFAULT nextval('reimbursement.events_global_position_seq'),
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

-- Pre-allocated initial partitions
CREATE TABLE IF NOT EXISTS reimbursement.events_p0000000001_p0010000000 PARTITION OF reimbursement.events
    FOR VALUES FROM (1) TO (10000001);

CREATE TABLE IF NOT EXISTS reimbursement.events_p0010000001_p0020000000 PARTITION OF reimbursement.events
    FOR VALUES FROM (10000001) TO (20000001);

CREATE TABLE IF NOT EXISTS reimbursement.events_p0020000001_p0030000000 PARTITION OF reimbursement.events
    FOR VALUES FROM (20000001) TO (30000001);

CREATE TABLE IF NOT EXISTS reimbursement.events_p0030000001_p0040000000 PARTITION OF reimbursement.events
    FOR VALUES FROM (30000001) TO (40000001);

-- Indexes on parent table (automatically applied to child partitions)
CREATE INDEX IF NOT EXISTS idx_events_stream 
    ON reimbursement.events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_events_event_type 
    ON reimbursement.events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_trace 
    ON reimbursement.events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_events_stream_type_position 
    ON reimbursement.events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_transaction_position 
    ON reimbursement.events (transaction_id, global_position);

-- Stream heads table tracks the current version of each stream
CREATE TABLE IF NOT EXISTS reimbursement.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated 
    ON reimbursement.stream_heads (updated_at);
