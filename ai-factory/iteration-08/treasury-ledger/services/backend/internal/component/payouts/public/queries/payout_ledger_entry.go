package queries

// PayoutLedgerEntry is the asynchronous presentation read model for a payout.
type PayoutLedgerEntry struct {
	PayoutID       string `json:"payout_id"`
	ExpenseID      string `json:"expense_id"`
	RecipientID    string `json:"recipient_id"`
	AmountCents    int64  `json:"amount_cents"`
	Status         string `json:"status"`
	AuditID        string `json:"audit_id"`
	IdempotencyKey string `json:"idempotency_key"`
	ExternalRef    string `json:"external_ref"`
	FailureCode    string `json:"failure_code"`
	Reason         string `json:"reason"`
	RetryCount     int64  `json:"retry_count"`
	UpdatedAt      string `json:"updated_at"`
}
