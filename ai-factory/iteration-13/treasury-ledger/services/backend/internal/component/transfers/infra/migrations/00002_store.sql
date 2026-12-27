-- +goose Up

-- Event Sourcing Infrastructure Migration
-- Generated: 2026-12-27T17:02:48+01:00

CREATE SCHEMA IF NOT EXISTS transfers;

-- Events table stores all domain events in append-only fashion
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
    
    -- Ensure version uniqueness per stream
    UNIQUE (stream_type, stream_id, stream_version)
);

-- Index for stream reads
CREATE INDEX IF NOT EXISTS idx_events_stream 
    ON transfers.events (stream_type, stream_id, stream_version);

-- Index for event type queries
CREATE INDEX IF NOT EXISTS idx_events_event_type 
    ON transfers.events (event_type, global_position);

-- Index for distributed trace lookups
CREATE INDEX IF NOT EXISTS idx_events_trace 
    ON transfers.events (trace_id) WHERE trace_id IS NOT NULL;

-- Index for scoped sequential reads (stream_type + global_position)
CREATE INDEX IF NOT EXISTS idx_events_stream_type_position 
    ON transfers.events (stream_type, global_position);

-- Index for transaction-ordered / snapshot-aware reads
CREATE INDEX IF NOT EXISTS idx_events_transaction_position 
    ON transfers.events (transaction_id, global_position);

-- Stream heads table tracks the current version of each stream
-- Provides O(1) version lookup for event append operations
-- Primary key (stream_type, stream_id) ensures one row per stream
CREATE TABLE IF NOT EXISTS transfers.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    PRIMARY KEY (stream_type, stream_id)
);

-- Index for observability
CREATE INDEX IF NOT EXISTS idx_stream_heads_updated 
    ON transfers.stream_heads (updated_at);
