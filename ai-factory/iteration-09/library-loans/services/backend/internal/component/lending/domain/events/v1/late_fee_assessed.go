package v1

import "time"

// LateFeeAssessed records assessment of a late fee for an overdue loan.
type LateFeeAssessed struct {
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	AmountCents int64     `json:"amount_cents"`
	OverdueDays int64     `json:"overdue_days"`
	AssessedAt  time.Time `json:"assessed_at"`
}

func (LateFeeAssessed) isEvent() {}
