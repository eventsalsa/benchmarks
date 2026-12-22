package queries

import "time"

// PatronLateFeeSummary is the read model summary of late fees assessed to a patron.
type PatronLateFeeSummary struct {
	PatronID         string
	FeeCount         int64
	TotalAmountCents int64
	LastAssessedAt   *time.Time
}
