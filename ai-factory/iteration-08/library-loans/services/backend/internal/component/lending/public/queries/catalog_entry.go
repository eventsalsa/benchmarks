package queries

import "time"

// CatalogEntry is the read model view of a library copy.
type CatalogEntry struct {
	CopyID            string
	ISBN              string
	Title             string
	DailyLateFeeCents int64
	MaxLoanDays       int64
	Status            string
	BorrowerPatronID  string
	DueAt             *time.Time
}
