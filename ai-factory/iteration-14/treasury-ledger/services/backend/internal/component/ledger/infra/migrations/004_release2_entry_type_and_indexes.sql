-- +goose Up
ALTER TABLE ledger.journal_entries
    ADD COLUMN IF NOT EXISTS entry_type TEXT,
    ADD COLUMN IF NOT EXISTS reverses_entry_id UUID;

UPDATE ledger.journal_entries
SET entry_type = CASE
    WHEN source_transfer_id IS NOT NULL THEN 'settlement'
    ELSE 'manual'
END
WHERE entry_type IS NULL;

ALTER TABLE ledger.journal_entries
    ALTER COLUMN entry_type SET NOT NULL;

-- +goose StatementBegin
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'chk_ledger_journal_entries_entry_type'
    ) THEN
        ALTER TABLE ledger.journal_entries
            ADD CONSTRAINT chk_ledger_journal_entries_entry_type
            CHECK (entry_type IN ('manual', 'settlement', 'reversal'));
    END IF;
END $$;
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS idx_ledger_journal_entries_entry_type_posted_at
    ON ledger.journal_entries (entry_type, posted_at DESC);

CREATE INDEX IF NOT EXISTS idx_ledger_journal_entries_currency_posted_at
    ON ledger.journal_entries (currency, posted_at DESC);

CREATE INDEX IF NOT EXISTS idx_ledger_journal_lines_account_entry
    ON ledger.journal_lines (account_id, entry_id);

-- +goose Down
DROP INDEX IF EXISTS ledger.idx_ledger_journal_lines_account_entry;
DROP INDEX IF EXISTS ledger.idx_ledger_journal_entries_currency_posted_at;
DROP INDEX IF EXISTS ledger.idx_ledger_journal_entries_entry_type_posted_at;
ALTER TABLE ledger.journal_entries
    DROP CONSTRAINT IF EXISTS chk_ledger_journal_entries_entry_type,
    DROP COLUMN IF EXISTS reverses_entry_id,
    DROP COLUMN IF EXISTS entry_type;
