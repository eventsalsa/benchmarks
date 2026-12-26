package v1

import "time"

type LateFeeAssessed struct {
	LateFeeID   string    `json:"late_fee_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	OverdueDays int64     `json:"overdue_days"`
	AmountCents int64     `json:"amount_cents"`
	AssessedAt  time.Time `json:"assessed_at"`
}
