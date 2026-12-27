-- +goose Up

-- Snapshots DDL Migration
-- Generated: 2026-12-27T17:02:48+01:00
--
-- Note: Snapshots contain derived, disposable cache data. This table can be
-- safely truncated or dropped at any time without data loss. Missing snapshots
-- will be transparently rehydrated on demand by replaying the event store log.

CREATE SCHEMA IF NOT EXISTS transfers;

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
