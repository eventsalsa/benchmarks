package domain

import "time"

type Event interface {
	EventType() string
}

type AuditRecord struct {
	ID            string
	SourceEventID string
	EventType     string
	LoanID        string
	PatronID      string
	CopyID        string
	Condition     string
	DaysOverdue   int64
	AmountCents   int64
	Currency      string
	Version       int64
	OccurredAt    time.Time
}
