-- +goose Up
-- Exact lookup index for CallNextPatient post-commit ID resolution (zero Limit: 100 scan).
CREATE INDEX IF NOT EXISTS idx_queue_entries_called_lookup
    ON reception.queue_entries (status, called_by, called_at)
    WHERE status = 'called';

-- +goose Down
DROP INDEX IF EXISTS reception.idx_queue_entries_called_lookup;
