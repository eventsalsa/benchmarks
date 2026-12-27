-- +goose Up

CREATE TABLE IF NOT EXISTS ledger.account_summaries (
    account_id           UUID PRIMARY KEY,
    owner_name           TEXT NOT NULL,
    account_number_last4 TEXT NOT NULL,
    routing_number_last4 TEXT NOT NULL,
    account_number_bidx  TEXT,
    account_type         TEXT NOT NULL,
    currency             TEXT NOT NULL CHECK (char_length(currency) = 3),
    allow_overdraft      BOOLEAN NOT NULL DEFAULT FALSE,
    status               TEXT NOT NULL,
    freeze_reason        TEXT NOT NULL DEFAULT '',
    version              BIGINT NOT NULL DEFAULT 0,
    opened_at            TIMESTAMPTZ NOT NULL,
    updated_at           TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uidx_account_summaries_bidx
    ON ledger.account_summaries (account_number_bidx)
    WHERE account_number_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS ledger.account_balances (
    account_id      UUID PRIMARY KEY,
    currency        TEXT NOT NULL CHECK (char_length(currency) = 3),
    available_minor BIGINT NOT NULL DEFAULT 0,
    posted_minor    BIGINT NOT NULL DEFAULT 0,
    version         BIGINT NOT NULL DEFAULT 0,
    updated_at      TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS ledger.ledger_entries (
    entry_id         UUID PRIMARY KEY,
    journal_entry_id UUID NOT NULL,
    transfer_id      UUID NOT NULL,
    account_id       UUID NOT NULL,
    direction        TEXT NOT NULL CHECK (direction IN ('debit', 'credit')),
    amount_minor     BIGINT NOT NULL CHECK (amount_minor > 0),
    currency         TEXT NOT NULL CHECK (char_length(currency) = 3),
    provider_ref     TEXT NOT NULL,
    posted_at        TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_ledger_entries_journal_direction UNIQUE (journal_entry_id, direction)
);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_account_posted
    ON ledger.ledger_entries (account_id, posted_at DESC);
CREATE INDEX IF NOT EXISTS idx_ledger_entries_transfer
    ON ledger.ledger_entries (transfer_id);
