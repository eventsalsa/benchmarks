package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

const (
	StatusUnpaid = "unpaid"
	StatusPaid   = "paid"
	StatusWaived = "waived"
)

type Event interface {
	EventType() string
}

type Fine struct {
	ID          string
	LoanID      string
	PatronID    string
	DaysOverdue int64
	AmountCents int64
	Currency    string
	Status      string
	WaiveReason string
	Version     int64
	AssessedAt  time.Time
	SettledAt   *time.Time
}

func InitialFine(id string) Fine { return Fine{ID: id} }

func EvolveFine(state Fine, ev Event) Fine {
	switch e := ev.(type) {
	case eventsv1.LateFeeAssessed:
		state.ID = e.FineID
		state.LoanID = e.LoanID
		state.PatronID = e.PatronID
		state.DaysOverdue = e.DaysOverdue
		state.AmountCents = e.AmountCents
		state.Currency = e.Currency
		state.Status = StatusUnpaid
		state.AssessedAt = e.AssessedAt
	case eventsv1.FinePaid:
		state.Status = StatusPaid
		t := e.PaidAt
		state.SettledAt = &t
	case eventsv1.FineWaived:
		state.Status = StatusWaived
		state.WaiveReason = e.Reason
		t := e.WaivedAt
		state.SettledAt = &t
	}
	state.Version++
	return state
}

func AssessLateFee(state Fine, loanID, patronID string, daysOverdue, amountCents int64, currency string, now time.Time) ([]Event, error) {
	if state.Version > 0 {
		return nil, ErrFineAlreadyAssessed
	}
	if daysOverdue <= 0 || amountCents <= 0 {
		return nil, ErrInvalidFineAmount
	}
	cur := strings.TrimSpace(currency)
	if cur == "" {
		cur = "USD"
	}
	return []Event{eventsv1.LateFeeAssessed{
		FineID:      state.ID,
		LoanID:      loanID,
		PatronID:    patronID,
		DaysOverdue: daysOverdue,
		AmountCents: amountCents,
		Currency:    cur,
		AssessedAt:  now.UTC(),
	}}, nil
}

func Pay(state Fine, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrFineNotFound
	}
	if state.Status != StatusUnpaid {
		return nil, ErrFineNotUnpaid
	}
	return []Event{eventsv1.FinePaid{
		FineID: state.ID,
		PaidAt: now.UTC(),
	}}, nil
}

func Waive(state Fine, reason string, now time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrFineNotFound
	}
	if state.Status != StatusUnpaid {
		return nil, ErrFineNotUnpaid
	}
	r := strings.TrimSpace(reason)
	if r == "" {
		return nil, ErrMissingWaiveReason
	}
	return []Event{eventsv1.FineWaived{
		FineID:   state.ID,
		Reason:   r,
		WaivedAt: now.UTC(),
	}}, nil
}
