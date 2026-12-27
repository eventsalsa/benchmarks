-- +goose Up
CREATE TABLE IF NOT EXISTS fines.outbox (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS fines.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

CREATE TABLE IF NOT EXISTS fines.patron_fine_balances (
    patron_id          UUID PRIMARY KEY,
    total_unpaid_cents BIGINT NOT NULL CHECK (total_unpaid_cents >= 0),
    updated_at         TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE IF EXISTS fines.patron_fine_balances;
DROP TABLE IF EXISTS fines.outbox_offsets;
DROP TABLE IF EXISTS fines.outbox;
