-- +goose Up
-- Consumer Infrastructure Migration
-- Generated: 2026-12-27T17:02:06+01:00
--
-- These tables coordinate distributed consumer execution:
-- - reception.consumer_instances tracks consumer instances and heartbeats
-- - reception.consumer_assignments maps handlers to consumer instances
-- - reception.consumer_checkpoints stores each handler's last processed event cursor (last_transaction_id, last_position)
-- - reception.consumer_leader_leases manages active leader leases
CREATE SCHEMA IF NOT EXISTS reception;

CREATE TABLE IF NOT EXISTS reception.consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_instances_heartbeat
    ON reception.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS reception.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES reception.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_assignments_instance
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

-- +goose Down
DROP TABLE IF EXISTS reception.consumer_leader_leases;
DROP TABLE IF EXISTS reception.consumer_checkpoints;
DROP TABLE IF EXISTS reception.consumer_assignments;
DROP TABLE IF EXISTS reception.consumer_instances;
