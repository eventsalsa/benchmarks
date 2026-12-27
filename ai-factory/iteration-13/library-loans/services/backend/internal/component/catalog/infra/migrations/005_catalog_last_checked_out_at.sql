-- +goose Up
-- Producer-clock checkout watermark columns on catalog.copies so immediate re-checkouts
-- are never dropped when compared against consumer HandleLoanReturned processing time.
ALTER TABLE catalog.copies
    ADD COLUMN IF NOT EXISTS last_checked_out_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_loan_id TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE catalog.copies
    DROP COLUMN IF EXISTS last_loan_id,
    DROP COLUMN IF EXISTS last_checked_out_at;
