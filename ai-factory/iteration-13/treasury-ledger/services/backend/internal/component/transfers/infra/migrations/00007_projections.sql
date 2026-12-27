-- +goose Up

CREATE TABLE IF NOT EXISTS transfers.idempotency_keys (
    transfer_id          UUID PRIMARY KEY,
    idempotency_key_bidx TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS uidx_idempotency_keys_bidx
    ON transfers.idempotency_keys (idempotency_key_bidx)
    WHERE idempotency_key_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS transfers.transfer_summaries (
    transfer_id               UUID PRIMARY KEY,
    source_account_id         UUID NOT NULL,
    destination_account_id    UUID NOT NULL,
    beneficiary_name          TEXT NOT NULL,
    beneficiary_account_last4 TEXT NOT NULL,
    beneficiary_routing_last4 TEXT NOT NULL,
    amount_minor              BIGINT NOT NULL CHECK (amount_minor > 0),
    currency                  TEXT NOT NULL CHECK (char_length(currency) = 3),
    reference                 TEXT,
    idempotency_key           TEXT NOT NULL,
    status                    TEXT NOT NULL,
    provider_ref              TEXT NOT NULL DEFAULT '',
    failure_reason            TEXT NOT NULL DEFAULT '',
    cancel_reason             TEXT NOT NULL DEFAULT '',
    created_by                TEXT NOT NULL,
    version                   BIGINT NOT NULL DEFAULT 0,
    created_at                TIMESTAMPTZ NOT NULL,
    updated_at                TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_transfer_summaries_status_created
    ON transfers.transfer_summaries (status, created_at DESC);
