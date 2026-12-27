package domain

import (
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

const (
	// LateFeeCentsPerDay is $1.00 USD per full overdue day.
	LateFeeCentsPerDay int64 = 100
	// CurrencyUSD is the canonical late-fee currency.
	CurrencyUSD = "USD"
)

// Status represents the lifecycle status of a Fine.
type Status string

const (
	StatusUnknown Status = ""
	StatusOpen    Status = "open"
	StatusPaid    Status = "paid"
	StatusWaived  Status = "waived"
)

// Fine is the pure state of the Fine aggregate.
type Fine struct {
	ID          string
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	AmountCents int64
	Currency    string
	Status      Status
	WaiveReason *string
	AssessedAt  time.Time
	SettledAt   *time.Time
}

// InitialFine returns an empty Fine state.
func InitialFine(id string) Fine {
	return Fine{ID: id}
}

// EvolveFine applies a domain event to a Fine state.
func EvolveFine(s Fine, ev any) Fine {
	switch e := ev.(type) {
	case eventsv1.LateFeeAssessed:
		s.ID = e.FineID
		s.LoanID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.OverdueDays = e.OverdueDays
		s.AmountCents = e.AmountCents
		s.Currency = e.Currency
		s.Status = StatusOpen
		s.WaiveReason = nil
		s.AssessedAt = e.AssessedAt.UTC()
		s.SettledAt = nil
	case eventsv1.FinePaid:
		t := e.PaidAt.UTC()
		s.Status = StatusPaid
		s.SettledAt = &t
	case eventsv1.FineWaived:
		t := e.WaivedAt.UTC()
		r := e.Reason
		s.Status = StatusWaived
		s.WaiveReason = &r
		s.SettledAt = &t
	}
	return s
}
