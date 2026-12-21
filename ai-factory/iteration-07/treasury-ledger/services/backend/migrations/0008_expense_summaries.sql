CREATE TABLE IF NOT EXISTS expenses.expense_summaries (
    expense_id TEXT PRIMARY KEY,
    submitter_id TEXT NOT NULL,
    title TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    currency TEXT NOT NULL,
    status TEXT NOT NULL,
    approver_id TEXT NOT NULL DEFAULT '',
    rejection_reason TEXT NOT NULL DEFAULT '',
    receipt_count BIGINT NOT NULL DEFAULT 0,
    version BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_expense_summaries_status
    ON expenses.expense_summaries (status, expense_id);
