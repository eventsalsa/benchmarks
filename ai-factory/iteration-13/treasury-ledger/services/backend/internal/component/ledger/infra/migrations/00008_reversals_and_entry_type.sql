-- +goose Up

ALTER TABLE ledger.ledger_entries
    ADD COLUMN IF NOT EXISTS entry_type      TEXT NOT NULL DEFAULT 'settlement' CHECK (entry_type IN ('settlement', 'reversal')),
    ADD COLUMN IF NOT EXISTS reversal_reason TEXT;

CREATE INDEX IF NOT EXISTS idx_ledger_entries_currency_type_posted
    ON ledger.ledger_entries (currency, entry_type, posted_at DESC);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_posted
    ON ledger.ledger_entries (posted_at DESC);
