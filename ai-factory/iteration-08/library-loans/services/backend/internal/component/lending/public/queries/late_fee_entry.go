package queries

import "time"

// LateFeeEntry is the read model view of an assessed late fee.
type LateFeeEntry struct {
	FeeID       string
	CopyID      string
	PatronID    string
	ReturnRef   string
	DaysLate    int64
	AmountCents int64
	AssessedAt  time.Time
}
