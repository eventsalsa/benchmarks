package events

type LateFeeAssessed struct {
	CopyID      string `json:"copy_id"`
	LoanID      string `json:"loan_id"`
	PatronID    string `json:"patron_id"`
	DaysOverdue int64  `json:"days_overdue"`
	AmountCents int64  `json:"amount_cents"`
	AssessedAt  string `json:"assessed_at"`
}

func (LateFeeAssessed) EventName() string { return "LateFeeAssessed" }
