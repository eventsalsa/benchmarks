ALTER TABLE expense.expense_summaries ADD COLUMN IF NOT EXISTS cost_center text NOT NULL DEFAULT '';

ALTER TABLE reimbursement.reimbursement_summaries ADD COLUMN IF NOT EXISTS cost_center text NOT NULL DEFAULT '';
