-- +goose Up
ALTER TABLE reception.queue_board
    ADD COLUMN IF NOT EXISTS escalation_reason TEXT,
    ADD COLUMN IF NOT EXISTS referral_requested BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS referral_specialty TEXT;

-- +goose Down
ALTER TABLE reception.queue_board
    DROP COLUMN IF EXISTS referral_specialty,
    DROP COLUMN IF EXISTS referral_requested,
    DROP COLUMN IF EXISTS escalation_reason;
