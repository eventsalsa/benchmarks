CREATE TABLE IF NOT EXISTS ledger.account_balances (
    account_id TEXT NOT NULL,
    currency TEXT NOT NULL,
    total_debited_minor BIGINT NOT NULL DEFAULT 0,
    total_credited_minor BIGINT NOT NULL DEFAULT 0,
    net_balance_minor BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (account_id, currency)
);

CREATE TABLE IF NOT EXISTS ledger.account_balance_entries (
    entry_id UUID NOT NULL,
    event_type TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (entry_id, event_type)
);

CREATE TABLE IF NOT EXISTS ledger.journal_entries (
    entry_id UUID PRIMARY KEY,
    transfer_id UUID NOT NULL UNIQUE,
    source_account_id TEXT NOT NULL,
    destination_account_id TEXT NOT NULL,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    provider_reference TEXT NOT NULL,
    status TEXT NOT NULL,
    reversal_reason TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 0,
    posted_at TIMESTAMPTZ NOT NULL,
    reversed_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_journal_entries_source_account
    ON ledger.journal_entries (source_account_id);

CREATE INDEX IF NOT EXISTS idx_journal_entries_destination_account
    ON ledger.journal_entries (destination_account_id);
