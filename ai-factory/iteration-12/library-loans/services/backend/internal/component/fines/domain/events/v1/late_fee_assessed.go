package events

type LateFeeAssessed struct {
	FineID      string `json:"fine_id"`
	LoanID      string `json:"loan_id"`
	PatronID    string `json:"patron_id"`
	OverdueDays int64  `json:"overdue_days"`
	AmountCents int64  `json:"amount_cents"`
}
