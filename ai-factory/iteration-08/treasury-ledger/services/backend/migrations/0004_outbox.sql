-- Unpartitioned BYTEA SQL outbox matching watermill-sql/v4 default DDL.

CREATE TABLE IF NOT EXISTS public.outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS public.outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

INSERT INTO public.outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
VALUES ('payouts.outbox_forwarder', 0, '0')
ON CONFLICT DO NOTHING;
