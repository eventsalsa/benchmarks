package commands

// RecordPayoutAudit is the public v1 command contract for recording a payout audit snapshot.
type RecordPayoutAudit struct {
	AuditID     string `json:"audit_id"`
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	AmountCents int64  `json:"amount_cents"`
	RecordedAt  string `json:"recorded_at"`
}
