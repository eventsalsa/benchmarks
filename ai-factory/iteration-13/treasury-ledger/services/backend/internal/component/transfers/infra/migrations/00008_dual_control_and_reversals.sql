-- +goose Up

ALTER TABLE transfers.transfer_summaries
    ADD COLUMN IF NOT EXISTS requires_approval BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS approved_by       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS approval_reason   TEXT,
    ADD COLUMN IF NOT EXISTS approved_at       TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS rejected_by       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS rejection_reason  TEXT,
    ADD COLUMN IF NOT EXISTS rejected_at       TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS reversed_by       TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reversal_reason   TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reversed_at       TIMESTAMPTZ;
