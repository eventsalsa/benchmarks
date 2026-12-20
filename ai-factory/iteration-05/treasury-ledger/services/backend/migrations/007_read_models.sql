-- Inline read models maintained synchronously inside write transactions.
CREATE TABLE IF NOT EXISTS expense.expense_summaries (
    expense_id TEXT PRIMARY KEY,
    employee_id TEXT NOT NULL,
    currency TEXT NOT NULL,
    description TEXT NOT NULL,
    total_cents BIGINT NOT NULL,
    status TEXT NOT NULL,
    approver_id TEXT NOT NULL DEFAULT '',
    approved_at TIMESTAMPTZ,
    rejection_reason TEXT NOT NULL DEFAULT '',
    rejected_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE TABLE IF NOT EXISTS reimbursement.reimbursement_summaries (
    reimbursement_id TEXT PRIMARY KEY,
    expense_id TEXT NOT NULL,
    employee_id TEXT NOT NULL,
    currency TEXT NOT NULL,
    amount_cents BIGINT NOT NULL,
    status TEXT NOT NULL,
    requested_at TIMESTAMPTZ,
    bank_reference TEXT NOT NULL DEFAULT '',
    settled_at TIMESTAMPTZ,
    failure_reason TEXT NOT NULL DEFAULT '',
    failed_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);
