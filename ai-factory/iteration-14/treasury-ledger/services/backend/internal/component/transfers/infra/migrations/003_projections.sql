-- +goose Up
CREATE TABLE IF NOT EXISTS transfers.transfer_summaries (
    transfer_id UUID PRIMARY KEY,
    source_account_id UUID NOT NULL,
    destination_account_id UUID NOT NULL,
    destination_account_last4 TEXT NOT NULL,
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency CHAR(3) NOT NULL,
    idempotency_key TEXT NOT NULL,
    status TEXT NOT NULL,
    provider_ref TEXT NOT NULL DEFAULT '',
    failure_reason_code TEXT NOT NULL DEFAULT '',
    journal_entry_id TEXT NOT NULL DEFAULT '',
    initiated_by TEXT NOT NULL,
    bank_details_erased BOOLEAN NOT NULL DEFAULT FALSE,
    version BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_transfer_summaries_idempotency_key UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_status_created
    ON transfers.transfer_summaries (status, created_at DESC, transfer_id DESC);

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_currency_created
    ON transfers.transfer_summaries (currency, created_at DESC, transfer_id DESC);

-- +goose Down
DROP TABLE IF EXISTS transfers.transfer_summaries;
