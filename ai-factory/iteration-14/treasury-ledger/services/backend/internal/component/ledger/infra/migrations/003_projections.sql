-- +goose Up
CREATE TABLE IF NOT EXISTS ledger.account_balances (
    account_id UUID PRIMARY KEY,
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('asset', 'liability', 'equity', 'revenue', 'expense')),
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('open', 'closed')),
    debit_total_minor BIGINT NOT NULL DEFAULT 0,
    credit_total_minor BIGINT NOT NULL DEFAULT 0,
    balance_minor BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT uq_ledger_account_balances_code UNIQUE (code)
);

CREATE INDEX IF NOT EXISTS idx_ledger_account_balances_status_currency
    ON ledger.account_balances (status, currency, account_id);

CREATE TABLE IF NOT EXISTS ledger.journal_entries (
    entry_id UUID PRIMARY KEY,
    source_transfer_id UUID,
    idempotency_key TEXT NOT NULL,
    currency CHAR(3) NOT NULL,
    total_minor BIGINT NOT NULL CHECK (total_minor > 0),
    description TEXT NOT NULL DEFAULT '',
    posted_by TEXT NOT NULL,
    posted_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL,
    CONSTRAINT uq_ledger_journal_entries_idempotency_key UNIQUE (idempotency_key)
);

CREATE INDEX IF NOT EXISTS idx_ledger_journal_entries_source_transfer
    ON ledger.journal_entries (source_transfer_id)
    WHERE source_transfer_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_ledger_journal_entries_posted_at
    ON ledger.journal_entries (posted_at DESC, entry_id DESC);

CREATE TABLE IF NOT EXISTS ledger.journal_lines (
    line_id BIGSERIAL PRIMARY KEY,
    entry_id UUID NOT NULL REFERENCES ledger.journal_entries(entry_id) ON DELETE RESTRICT,
    account_id UUID NOT NULL REFERENCES ledger.account_balances(account_id) ON DELETE RESTRICT,
    direction TEXT NOT NULL CHECK (direction IN ('debit', 'credit')),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency CHAR(3) NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_ledger_journal_lines_entry
    ON ledger.journal_lines (entry_id);

CREATE INDEX IF NOT EXISTS idx_ledger_journal_lines_account
    ON ledger.journal_lines (account_id);

-- +goose Down
DROP TABLE IF EXISTS ledger.journal_lines;
DROP TABLE IF EXISTS ledger.journal_entries;
DROP TABLE IF EXISTS ledger.account_balances;
