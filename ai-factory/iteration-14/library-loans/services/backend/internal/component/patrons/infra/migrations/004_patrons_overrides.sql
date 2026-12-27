-- +goose Up
ALTER TABLE patrons.patrons
    ADD COLUMN IF NOT EXISTS last_override_reason TEXT,
    ADD COLUMN IF NOT EXISTS last_overridden_by   TEXT,
    ADD COLUMN IF NOT EXISTS last_overridden_at   TIMESTAMPTZ;

ALTER TABLE patrons.patron_profiles
    ADD COLUMN IF NOT EXISTS last_override_reason TEXT,
    ADD COLUMN IF NOT EXISTS last_overridden_by   TEXT,
    ADD COLUMN IF NOT EXISTS last_overridden_at   TIMESTAMPTZ;

-- +goose Down
ALTER TABLE patrons.patron_profiles
    DROP COLUMN IF EXISTS last_overridden_at,
    DROP COLUMN IF EXISTS last_overridden_by,
    DROP COLUMN IF EXISTS last_override_reason;

ALTER TABLE patrons.patrons
    DROP COLUMN IF EXISTS last_overridden_at,
    DROP COLUMN IF EXISTS last_overridden_by,
    DROP COLUMN IF EXISTS last_override_reason;
