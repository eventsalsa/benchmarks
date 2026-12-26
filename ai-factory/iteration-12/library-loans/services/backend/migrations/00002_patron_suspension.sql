-- +goose Up
ALTER TABLE patrons.patrons
    ADD COLUMN IF NOT EXISTS suspended BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS suspension_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS unpaid_cents BIGINT NOT NULL DEFAULT 0;

ALTER TABLE patrons.patron_directory
    ADD COLUMN IF NOT EXISTS suspended BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS suspension_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS unpaid_cents BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE patrons.patron_directory
    DROP COLUMN IF EXISTS unpaid_cents,
    DROP COLUMN IF EXISTS suspension_reason,
    DROP COLUMN IF EXISTS suspended;

ALTER TABLE patrons.patrons
    DROP COLUMN IF EXISTS unpaid_cents,
    DROP COLUMN IF EXISTS suspension_reason,
    DROP COLUMN IF EXISTS suspended;
