ALTER TABLE lending_copies
    ADD COLUMN IF NOT EXISTS ready_reservation_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS ready_patron_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS reservations_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS cancelled_reservation_ids_json JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE TABLE IF NOT EXISTS reservations (
    reservation_id UUID PRIMARY KEY,
    copy_id UUID NOT NULL,
    patron_id UUID NOT NULL,
    status TEXT NOT NULL,
    queue_position BIGINT NOT NULL,
    reserved_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_reservations_copy_queue
    ON reservations(copy_id, queue_position);

CREATE TABLE IF NOT EXISTS patron_late_fee_summaries (
    patron_id UUID PRIMARY KEY,
    fee_count BIGINT NOT NULL DEFAULT 0,
    total_amount_cents BIGINT NOT NULL DEFAULT 0,
    last_assessed_at TIMESTAMPTZ NOT NULL
);
