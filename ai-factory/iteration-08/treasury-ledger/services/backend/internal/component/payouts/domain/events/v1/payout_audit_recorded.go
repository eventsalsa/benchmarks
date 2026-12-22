package v1

// PayoutAuditRecorded records an independent audit snapshot of a queued payout.
type PayoutAuditRecorded struct {
	AuditID     string `json:"audit_id"`
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	AmountCents int64  `json:"amount_cents"`
	RecordedAt  string `json:"recorded_at"`
}
