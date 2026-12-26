CREATE TABLE IF NOT EXISTS transfers.transfer_idempotency_keys (
    idempotency_key TEXT PRIMARY KEY,
    transfer_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS transfers.transfer_summaries (
    transfer_id UUID PRIMARY KEY,
    customer_id UUID NOT NULL,
    source_account_id TEXT NOT NULL,
    destination_account_id TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL,
    provider_reference TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    cancel_reason TEXT NOT NULL DEFAULT '',
    account_number_bidx TEXT NULL,
    beneficiary_name_enc BYTEA NULL,
    beneficiary_account_number_enc BYTEA NULL,
    beneficiary_routing_number_enc BYTEA NULL,
    banking_details_erased BOOLEAN NOT NULL DEFAULT FALSE,
    settlement_notified BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL DEFAULT 0,
    initiated_at TIMESTAMPTZ NOT NULL,
    submitted_at TIMESTAMPTZ NULL,
    settled_at TIMESTAMPTZ NULL,
    failed_at TIMESTAMPTZ NULL,
    cancelled_at TIMESTAMPTZ NULL,
    erased_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_account_bidx
    ON transfers.transfer_summaries (account_number_bidx)
    WHERE account_number_bidx IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_customer_id
    ON transfers.transfer_summaries (customer_id);

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_status
    ON transfers.transfer_summaries (status);

CREATE TABLE IF NOT EXISTS transfers.transfer_audit_log (
    id BIGSERIAL PRIMARY KEY,
    transfer_id UUID NOT NULL,
    event_id TEXT NOT NULL UNIQUE,
    event_type TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    occurred_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transfer_audit_log_transfer_id
    ON transfers.transfer_audit_log (transfer_id, id);
