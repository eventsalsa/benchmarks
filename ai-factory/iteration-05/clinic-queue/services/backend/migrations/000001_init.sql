-- Event Sourcing Infrastructure Migration

CREATE TABLE IF NOT EXISTS events (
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
    ON events (stream_type, stream_id, stream_version);

CREATE INDEX IF NOT EXISTS idx_events_event_type
    ON events (event_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_trace
    ON events (trace_id) WHERE trace_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_events_stream_type_position
    ON events (stream_type, global_position);

CREATE INDEX IF NOT EXISTS idx_events_transaction_position
    ON events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);

CREATE INDEX IF NOT EXISTS idx_stream_heads_updated
    ON stream_heads (updated_at);

-- Consumer Infrastructure Migration

CREATE TABLE IF NOT EXISTS consumer_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_instances_heartbeat
    ON consumer_instances (heartbeat_at);

CREATE TABLE IF NOT EXISTS consumer_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES consumer_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_consumer_assignments_instance
    ON consumer_assignments (instance_id);

CREATE TABLE IF NOT EXISTS consumer_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS consumer_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES consumer_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Encryption Key Store Migration (schema public)

CREATE TABLE IF NOT EXISTS public.encryption_keys (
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
    ON public.encryption_keys(scope, scope_id)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_encryption_keys_kek_id
    ON public.encryption_keys(kek_id, scope, scope_id, key_version);

-- Triage Read Model (non-PII: no contact_phone column)

CREATE TABLE IF NOT EXISTS triage_queue (
    ticket_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    patient_name TEXT NOT NULL,
    complaint TEXT NOT NULL,
    checked_in_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL,
    contact_erased BOOLEAN NOT NULL DEFAULT FALSE,
    priority TEXT NOT NULL DEFAULT '',
    heart_rate_bpm BIGINT NOT NULL DEFAULT 0,
    temperature_c10 BIGINT NOT NULL DEFAULT 0,
    assessed_by TEXT NOT NULL DEFAULT '',
    assessed_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_triage_queue_checked_in_at
    ON triage_queue (checked_in_at, ticket_id);

CREATE TABLE IF NOT EXISTS triage_erased_patients (
    patient_id TEXT PRIMARY KEY,
    erased_at TIMESTAMPTZ NOT NULL
);

-- Consultation Read Model

CREATE TABLE IF NOT EXISTS consultations (
    consultation_id TEXT PRIMARY KEY,
    ticket_id TEXT NOT NULL,
    patient_id TEXT NOT NULL,
    priority TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL,
    assigned_physician_id TEXT NOT NULL DEFAULT '',
    physician_id TEXT NOT NULL DEFAULT '',
    disposition TEXT NOT NULL DEFAULT '',
    completed_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_consultations_ticket_id
    ON consultations (ticket_id);
