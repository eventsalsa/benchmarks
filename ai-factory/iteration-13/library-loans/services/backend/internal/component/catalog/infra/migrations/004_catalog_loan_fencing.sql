-- +goose Up
-- Per-loan idempotency and out-of-order fencing table for catalog copy transitions.
-- Owned strictly by the catalog schema and updated inside the same pgx.Tx as catalog.copies.
CREATE TABLE IF NOT EXISTS catalog.processed_loans (
    loan_id    TEXT PRIMARY KEY,
    copy_id    TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN ('checked_out', 'returned')),
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_catalog_processed_loans_copy
    ON catalog.processed_loans (copy_id, state);

-- +goose Down
DROP TABLE IF EXISTS catalog.processed_loans;
