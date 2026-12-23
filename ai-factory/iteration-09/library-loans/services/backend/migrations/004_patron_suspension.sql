ALTER TABLE patrons
    ADD COLUMN IF NOT EXISTS suspended BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS suspension_late_fee_count BIGINT,
    ADD COLUMN IF NOT EXISTS suspension_cleared_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS late_fees_patron_assessed_idx
    ON late_fees (patron_id, assessed_at);
