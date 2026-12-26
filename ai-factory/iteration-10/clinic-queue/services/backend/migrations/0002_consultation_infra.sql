-- +goose Up
CREATE SCHEMA IF NOT EXISTS consultation;
-- Event Sourcing Infrastructure Migration
-- Generated: 2026-12-26T14:23:12+01:00

CREATE SCHEMA IF NOT EXISTS consultation;

-- Events table stores all domain events in append-only fashion
CREATE TABLE IF NOT EXISTS consultation.events (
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
    ON consultation.events (stream_type, stream_id, stream_version);

-- Index for event type queries
CREATE INDEX IF NOT EXISTS idx_events_event_type 
    ON consultation.events (event_type, global_position);

-- Index for distributed trace lookups
CREATE INDEX IF NOT EXISTS idx_events_trace 
    ON consultation.events (trace_id) WHERE trace_id IS NOT NULL;

-- Index for scoped sequential reads (stream_type + global_position)
CREATE INDEX IF NOT EXISTS idx_events_stream_type_position 
    ON consultation.events (stream_type, global_position);

-- Index for transaction-ordered / snapshot-aware reads
CREATE INDEX IF NOT EXISTS idx_events_transaction_position 
    ON consultation.events (transaction_id, global_position);

-- Stream heads table tracks the current version of each stream
-- Provides O(1) version lookup for event append operations
-- Primary key (stream_type, stream_id) ensures one row per stream
CREATE TABLE IF NOT EXISTS consultation.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    PRIMARY KEY (stream_type, stream_id)
);

-- Index for observability
CREATE INDEX IF NOT EXISTS idx_stream_heads_updated 
    ON consultation.stream_heads (updated_at);
-- Snapshots DDL Migration
-- Generated: 2026-12-26T14:23:12+01:00
--
-- Note: Snapshots contain derived, disposable cache data. This table can be
-- safely truncated or dropped at any time without data loss. Missing snapshots
-- will be transparently rehydrated on demand by replaying the event store log.

CREATE SCHEMA IF NOT EXISTS consultation;

CREATE TABLE IF NOT EXISTS consultation.snapshots (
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
-- Consumer Infrastructure Migration
-- Generated: 2026-12-26T14:23:12+01:00
--
-- These tables coordinate distributed consumer execution:
-- - consultation.consumer_instances tracks consumer instances and heartbeats
-- - consultation.consumer_assignments maps handlers to consumer instances
-- - consultation.consumer_checkpoints stores each handler's last processed event cursor (last_transaction_id, last_position)
-- - consultation.consumer_leader_leases manages active leader leases
CREATE SCHEMA IF NOT EXISTS consultation;

CREATE TABLE IF NOT EXISTS consultation.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_instances_heartbeat
    ON consultation.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS consultation.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES consultation.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_assignments_instance
    ON consultation.consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS consultation.consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS consultation.consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES consultation.consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS "consultation"."encryption_keys" (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    key_version INT NOT NULL,
    encrypted_dek BYTEA NOT NULL,
    kek_id TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    PRIMARY KEY (scope, scope_id, key_version),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> ''),
    CONSTRAINT key_version_positive CHECK (key_version > 0),
    CONSTRAINT encrypted_dek_not_empty CHECK (length(encrypted_dek) > 0),
    CONSTRAINT kek_id_not_empty CHECK (kek_id <> ''),
    CONSTRAINT revoked_after_created CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

CREATE UNIQUE INDEX IF NOT EXISTS "idx_encryption_keys_active"
    ON "consultation"."encryption_keys"(scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS "idx_encryption_keys_kek_id"
    ON "consultation"."encryption_keys"(kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS "consultation"."encryption_keys_tombstones" (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> '')
);
