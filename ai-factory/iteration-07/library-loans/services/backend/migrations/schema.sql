CREATE TABLE IF NOT EXISTS copies (
    id UUID PRIMARY KEY,
    version BIGINT NOT NULL,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('available', 'checked_out')),
    registered_at TIMESTAMPTZ NOT NULL,
    checked_out_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ,
    current_loan_id UUID,
    current_patron_id UUID,
    last_loan_id UUID,
    last_borrower_id UUID,
    returned_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS patron_accounts (
    id UUID PRIMARY KEY,
    version BIGINT NOT NULL,
    balance_cents BIGINT NOT NULL DEFAULT 0,
    assessed_loans JSONB NOT NULL DEFAULT '{}'::jsonb
);

CREATE TABLE IF NOT EXISTS copy_catalog (
    copy_id UUID PRIMARY KEY,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    status TEXT NOT NULL,
    current_loan_id UUID,
    current_patron_id UUID,
    due_at TIMESTAMPTZ,
    checked_out_at TIMESTAMPTZ,
    last_loan_id UUID,
    last_borrower_id UUID,
    returned_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS patron_late_fees (
    patron_id UUID PRIMARY KEY,
    total_fee_cents BIGINT NOT NULL DEFAULT 0,
    assessed_loans JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL,
    last_fee_cents BIGINT NOT NULL DEFAULT 0,
    last_loan_id UUID,
    last_copy_id UUID
);

ALTER TABLE patron_late_fees ADD COLUMN IF NOT EXISTS last_fee_cents BIGINT NOT NULL DEFAULT 0;
ALTER TABLE patron_late_fees ADD COLUMN IF NOT EXISTS last_loan_id UUID;
ALTER TABLE patron_late_fees ADD COLUMN IF NOT EXISTS last_copy_id UUID;

CREATE TABLE IF NOT EXISTS patron_late_fee_entries (
    patron_id UUID NOT NULL,
    loan_id UUID NOT NULL,
    copy_id UUID NOT NULL,
    late_days BIGINT NOT NULL,
    fee_cents BIGINT NOT NULL,
    assessed_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (patron_id, loan_id)
);

CREATE TABLE IF NOT EXISTS reservation_queues (
    id UUID PRIMARY KEY,
    version BIGINT NOT NULL,
    entries JSONB NOT NULL DEFAULT '[]'::jsonb
);

CREATE TABLE IF NOT EXISTS reservation_queue (
    reservation_id UUID PRIMARY KEY,
    copy_id UUID NOT NULL,
    patron_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued', 'ready', 'claimed', 'cancelled')),
    position BIGINT NOT NULL,
    loan_id UUID,
    placed_at TIMESTAMPTZ NOT NULL,
    ready_at TIMESTAMPTZ,
    claimed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_reservation_queue_copy_status_position
    ON reservation_queue (copy_id, status, position);

CREATE TABLE IF NOT EXISTS watermill_outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" JSON DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS watermill_offsets_lending_outbox (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);
