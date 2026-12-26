CREATE TABLE IF NOT EXISTS ledger.compliance_reviews (
    entry_id UUID PRIMARY KEY,
    transfer_id UUID NOT NULL UNIQUE,
    amount_minor BIGINT NOT NULL,
    currency TEXT NOT NULL,
    settlement_rail TEXT NOT NULL,
    settlement_batch_id TEXT NOT NULL,
    status TEXT NOT NULL,
    decision_notes TEXT NOT NULL DEFAULT '',
    version BIGINT NOT NULL DEFAULT 0,
    requested_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_compliance_reviews_status
    ON ledger.compliance_reviews (status);
