package v1

import "time"

type GetLateFee struct {
	LoanID string
}

type LateFeeView struct {
	LoanID      string
	PatronID    string
	AmountCents int64
	OverdueDays int64
	AssessedAt  time.Time
}
