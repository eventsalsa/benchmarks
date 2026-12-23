CREATE SCHEMA IF NOT EXISTS transfers;
CREATE SCHEMA IF NOT EXISTS ledger;
CREATE SCHEMA IF NOT EXISTS messaging;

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
CREATE INDEX IF NOT EXISTS idx_transfers_events_stream ON transfers.events (stream_type, stream_id, stream_version);
CREATE INDEX IF NOT EXISTS idx_transfers_events_event_type ON transfers.events (event_type, global_position);
CREATE INDEX IF NOT EXISTS idx_transfers_events_trace ON transfers.events (trace_id) WHERE trace_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_transfers_events_stream_type_position ON transfers.events (stream_type, global_position);
CREATE INDEX IF NOT EXISTS idx_transfers_events_transaction_position ON transfers.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS transfers.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);
CREATE INDEX IF NOT EXISTS idx_transfers_stream_heads_updated ON transfers.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS ledger.events (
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
CREATE INDEX IF NOT EXISTS idx_ledger_events_stream ON ledger.events (stream_type, stream_id, stream_version);
CREATE INDEX IF NOT EXISTS idx_ledger_events_event_type ON ledger.events (event_type, global_position);
CREATE INDEX IF NOT EXISTS idx_ledger_events_trace ON ledger.events (trace_id) WHERE trace_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_ledger_events_stream_type_position ON ledger.events (stream_type, global_position);
CREATE INDEX IF NOT EXISTS idx_ledger_events_transaction_position ON ledger.events (transaction_id, global_position);

CREATE TABLE IF NOT EXISTS ledger.stream_heads (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id)
);
CREATE INDEX IF NOT EXISTS idx_ledger_stream_heads_updated ON ledger.stream_heads (updated_at);

CREATE TABLE IF NOT EXISTS transfers.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
);

CREATE TABLE IF NOT EXISTS ledger.snapshots (
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    stream_version BIGINT NOT NULL,
    schema_version INT NOT NULL,
    payload BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (stream_type, stream_id, schema_version)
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
    CONSTRAINT encryption_scope_not_empty CHECK (scope <> ''),
    CONSTRAINT encryption_scope_id_not_empty CHECK (scope_id <> ''),
    CONSTRAINT encryption_key_version_positive CHECK (key_version > 0),
    CONSTRAINT encryption_dek_not_empty CHECK (length(encrypted_dek) > 0),
    CONSTRAINT encryption_kek_id_not_empty CHECK (kek_id <> ''),
    CONSTRAINT encryption_revoked_after_created CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_encryption_keys_active ON transfers.encryption_keys (scope, scope_id) WHERE revoked_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_encryption_keys_kek_id ON transfers.encryption_keys (kek_id, scope, scope_id, key_version);

CREATE TABLE IF NOT EXISTS transfers.encryption_keys_tombstones (
    scope TEXT NOT NULL,
    scope_id TEXT NOT NULL,
    destroyed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (scope, scope_id),
    CONSTRAINT encryption_tombstone_scope_not_empty CHECK (scope <> ''),
    CONSTRAINT encryption_tombstone_scope_id_not_empty CHECK (scope_id <> '')
);

CREATE TABLE IF NOT EXISTS transfers.transfer_summaries (
    transfer_id TEXT PRIMARY KEY,
    customer_id TEXT NOT NULL,
    status TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    source_account_last4 TEXT NOT NULL,
    destination_account_last4 TEXT NOT NULL,
    provider_reference TEXT,
    failure_code TEXT,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    settled_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ,
    stream_version BIGINT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_transfer_summaries_customer ON transfers.transfer_summaries (customer_id, created_at DESC);

CREATE TABLE IF NOT EXISTS ledger.ledger_postings (
    transfer_id TEXT PRIMARY KEY,
    debit_account_id TEXT NOT NULL,
    credit_account_id TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    settled_at TIMESTAMPTZ NOT NULL,
    posted_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ledger.account_balances (
    account_id TEXT NOT NULL,
    currency TEXT NOT NULL,
    debit_total_minor BIGINT NOT NULL DEFAULT 0,
    credit_total_minor BIGINT NOT NULL DEFAULT 0,
    balance_minor BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, currency)
);

CREATE TABLE IF NOT EXISTS transfers.outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS transfers.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

INSERT INTO transfers.outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
VALUES ('transfers.outbox_forwarder', 0, '0')
ON CONFLICT (consumer_group) DO NOTHING;

CREATE TABLE IF NOT EXISTS transfers.consumer_submission_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_submission_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES transfers.consumer_submission_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_submission_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_submission_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES transfers.consumer_submission_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS transfers.consumer_settlement_instances (
    instance_id UUID PRIMARY KEY,
    heartbeat_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_settlement_assignments (
    handler_name TEXT PRIMARY KEY,
    instance_id UUID REFERENCES transfers.consumer_settlement_instances(instance_id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_settlement_checkpoints (
    handler_name TEXT PRIMARY KEY,
    last_transaction_id xid8 NOT NULL DEFAULT '0',
    last_position BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS transfers.consumer_settlement_leader_leases (
    lease_key TEXT PRIMARY KEY,
    leader_id UUID REFERENCES transfers.consumer_settlement_instances(instance_id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS transfers.consumer_poison (
    id BIGSERIAL PRIMARY KEY,
    handler_name TEXT NOT NULL,
    stream_type TEXT NOT NULL,
    stream_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    event_id UUID NOT NULL,
    event_version INT NOT NULL,
    error_message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_transfers_consumer_poison_handler ON transfers.consumer_poison (handler_name, created_at DESC);

CREATE TABLE IF NOT EXISTS messaging.messages_transfers_integration_transfer_settled_v1 (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);
CREATE TABLE IF NOT EXISTS messaging.offsets_transfers_integration_transfer_settled_v1 (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

CREATE TABLE IF NOT EXISTS messaging.messages_transfers_notifications_settlement_requested_v1 (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);
CREATE TABLE IF NOT EXISTS messaging.offsets_transfers_notifications_settlement_requested_v1 (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

CREATE TABLE IF NOT EXISTS messaging.messages_treasury_poison_v1 (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);
CREATE TABLE IF NOT EXISTS messaging.offsets_treasury_poison_v1 (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);
