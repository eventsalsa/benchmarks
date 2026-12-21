CREATE TABLE IF NOT EXISTS lending.reservations (
    reservation_id TEXT PRIMARY KEY,
    copy_id TEXT NOT NULL REFERENCES lending.copies(copy_id) ON DELETE CASCADE,
    patron_id TEXT NOT NULL,
    status TEXT NOT NULL,
    queue_position BIGINT NOT NULL,
    reserved_at TIMESTAMPTZ NOT NULL,
    ready_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    fulfilled_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS reservations_copy_id_idx ON lending.reservations (copy_id);

CREATE TABLE IF NOT EXISTS lending.reservations_view (
    reservation_id TEXT PRIMARY KEY,
    copy_id TEXT NOT NULL,
    patron_id TEXT NOT NULL,
    status TEXT NOT NULL,
    queue_position BIGINT NOT NULL DEFAULT 0,
    reserved_at TIMESTAMPTZ,
    ready_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    last_version BIGINT NOT NULL DEFAULT 0
);

ALTER TABLE lending.catalog_views
    ADD COLUMN IF NOT EXISTS active_reservation_id TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS lending.catalog_cancelled_reservations (
    copy_id        TEXT NOT NULL,
    reservation_id TEXT NOT NULL,
    PRIMARY KEY (copy_id, reservation_id)
);

ALTER TABLE lending.copies DROP CONSTRAINT IF EXISTS copies_status_check;
ALTER TABLE lending.copies
    ADD CONSTRAINT copies_status_check CHECK (status IN ('available', 'checked_out', 'reserved'));
