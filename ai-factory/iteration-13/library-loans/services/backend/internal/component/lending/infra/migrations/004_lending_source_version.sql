-- +goose Up
-- Producer aggregate version columns for clock-independent causal ordering in lending sync aggregates.
ALTER TABLE lending.patron_standings
    ADD COLUMN IF NOT EXISTS source_version BIGINT NOT NULL DEFAULT 0;

ALTER TABLE lending.copy_availability
    ADD COLUMN IF NOT EXISTS source_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE lending.copy_availability
    DROP COLUMN IF EXISTS source_version;

ALTER TABLE lending.patron_standings
    DROP COLUMN IF EXISTS source_version;
