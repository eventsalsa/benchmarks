-- +goose Up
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

CREATE INDEX IF NOT EXISTS idx_events_stream
    ON transfers.events (stream_type, stream_id, stream_version);
CREATE INDEX IF NOT EXISTS idx_events_event_type
    ON transfers.events (event_type, global_position);
CREATE INDEX IF NOT EXISTS idx_events_trace
    ON transfers.events (trace_id) WHERE trace_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_events_stream_type_position
    ON transfers.events (stream_type, global_position);
CREATE INDEX IF NOT EXISTS idx_events_transaction_position
    ON transfers.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS transfers.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated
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

CREATE INDEX IF NOT EXISTS idx_consumer_instances_heartbeat
    ON transfers.consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS transfers.consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES transfers.consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_assignments_instance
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

CREATE TABLE IF NOT EXISTS transfers.encryption_keys (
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

CREATE UNIQUE INDEX IF NOT EXISTS idx_encryption_keys_active
    ON transfers.encryption_keys (scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_encryption_keys_kek_id
    ON transfers.encryption_keys (kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS transfers.encryption_keys_tombstones (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT scope_not_empty CHECK (scope <> ''),
    CONSTRAINT scope_id_not_empty CHECK (scope_id <> '')
);

CREATE TABLE IF NOT EXISTS transfers.dlq_entries (
    id UUID PRIMARY KEY,
    queue TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT '',
    original_id TEXT NOT NULL DEFAULT '',
    parent_id UUID,
    idempotency_key TEXT,
    subject_id TEXT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'redriving')),
    error_class TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    redrive_attempts INT NOT NULL DEFAULT 0 CHECK (redrive_attempts >= 0),
    last_redrive_error TEXT,
    payload BYTEA,
    payload_scrubbed_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    leased_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_dlq_entries_queue_idempotency
    ON transfers.dlq_entries (queue, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_dlq_entries_queue_status_created
    ON transfers.dlq_entries (queue, status, created_at, id);

CREATE INDEX IF NOT EXISTS idx_dlq_entries_subject_payload
    ON transfers.dlq_entries (subject_id)
    WHERE subject_id IS NOT NULL AND payload IS NOT NULL;

CREATE TABLE IF NOT EXISTS transfers.dlq_archive (
    id UUID NOT NULL,
    queue TEXT NOT NULL,
    source TEXT NOT NULL DEFAULT '',
    original_id TEXT NOT NULL DEFAULT '',
    parent_id UUID,
    idempotency_key TEXT,
    subject_id TEXT,
    error_class TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    attempts INT NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    redrive_attempts INT NOT NULL DEFAULT 0 CHECK (redrive_attempts >= 0),
    last_redrive_error TEXT,
    payload BYTEA,
    payload_scrubbed_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    outcome TEXT NOT NULL CHECK (outcome IN ('redriven', 'resolved', 'discarded')),
    actor TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    archived_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    original_created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (id)
);

CREATE INDEX IF NOT EXISTS idx_dlq_archive_queue_outcome_archived
    ON transfers.dlq_archive (queue, outcome, archived_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_dlq_archive_subject_payload
    ON transfers.dlq_archive (subject_id, archived_at)
    WHERE subject_id IS NOT NULL AND payload IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_dlq_archive_archived_at
    ON transfers.dlq_archive (archived_at, id);

-- +goose Down
DROP TABLE IF EXISTS transfers.dlq_archive;
DROP TABLE IF EXISTS transfers.dlq_entries;
DROP TABLE IF EXISTS transfers.encryption_keys_tombstones;
DROP TABLE IF EXISTS transfers.encryption_keys;
DROP TABLE IF EXISTS transfers.consumer_leader_leases;
DROP TABLE IF EXISTS transfers.consumer_checkpoints;
DROP TABLE IF EXISTS transfers.consumer_assignments;
DROP TABLE IF EXISTS transfers.consumer_instances;
DROP TABLE IF EXISTS transfers.snapshots;
DROP TABLE IF EXISTS transfers.stream_heads;
DROP TABLE IF EXISTS transfers.events;
