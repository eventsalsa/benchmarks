ALTER TABLE expenses.expense_summaries
  ADD COLUMN IF NOT EXISTS cost_center TEXT NOT NULL DEFAULT '';

ALTER TABLE payouts.payout_ledger
  ADD COLUMN IF NOT EXISTS cost_center TEXT NOT NULL DEFAULT '';
