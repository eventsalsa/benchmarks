CREATE TABLE IF NOT EXISTS payouts.payout_ledger (
    payout_id TEXT PRIMARY KEY,
    expense_id TEXT NOT NULL,
    submitter_id TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL,
    bank_reference TEXT NOT NULL DEFAULT '',
    failure_reason TEXT NOT NULL DEFAULT '',
    last_webhook_id TEXT NOT NULL DEFAULT '',
    requested_by TEXT NOT NULL DEFAULT '',
    attempt_count BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payout_ledger_expense
    ON payouts.payout_ledger (expense_id);

CREATE INDEX IF NOT EXISTS idx_payout_ledger_status
    ON payouts.payout_ledger (status, payout_id);
