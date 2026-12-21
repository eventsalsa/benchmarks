package queries

import "time"

// PayoutLedgerEntry is the presentation read model row for a payout.
type PayoutLedgerEntry struct {
	UpdatedAt     time.Time `json:"updated_at"`
	PayoutID      string    `json:"payout_id"`
	ExpenseID     string    `json:"expense_id"`
	SubmitterID   string    `json:"submitter_id"`
	Currency      string    `json:"currency"`
	CostCenter    string    `json:"cost_center"`
	Status        string    `json:"status"`
	BankReference string    `json:"bank_reference"`
	FailureReason string    `json:"failure_reason"`
	LastWebhookID string    `json:"last_webhook_id"`
	RequestedBy   string    `json:"requested_by"`
	AmountCents   int64     `json:"amount_cents"`
	AttemptCount  int64     `json:"attempt_count"`
	Version       int64     `json:"version"`
}

// GetPayoutLedger retrieves one payout ledger row by payout id.
type GetPayoutLedger struct {
	PayoutID string `json:"payout_id"`
}
