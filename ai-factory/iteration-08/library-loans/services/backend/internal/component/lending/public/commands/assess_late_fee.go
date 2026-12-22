package commands

import "time"

// AssessLateFee is the public command contract for assessing a late fee.
type AssessLateFee struct {
	FeeID       string
	CopyID      string
	PatronID    string
	ReturnRef   string
	DaysLate    int64
	AmountCents int64
	AssessedAt  time.Time
}
