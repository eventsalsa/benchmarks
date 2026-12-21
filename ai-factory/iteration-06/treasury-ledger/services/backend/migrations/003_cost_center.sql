-- Wave 2 cost center evolution for expenses and payouts read models.

ALTER TABLE expenses.expense_summaries
    ADD COLUMN IF NOT EXISTS cost_center TEXT NOT NULL DEFAULT 'GENERAL';

ALTER TABLE payouts.payout_ledger
    ADD COLUMN IF NOT EXISTS cost_center TEXT NOT NULL DEFAULT 'GENERAL';
