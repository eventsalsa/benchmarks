package domain

import (
	"math"
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
)

const (
	DefaultLoanDuration = 14 * 24 * time.Hour
	MaxActiveLoans      = 5
	DailyLateFeeCents   = int64(100)
	DefaultCurrency     = "USD"

	StatusActive   = "active"
	StatusReturned = "returned"

	ConditionIntact  = "intact"
	ConditionDamaged = "damaged"
)

type Event interface {
	EventType() string
}

type Loan struct {
	ID              string
	PatronID        string
	CopyID          string
	Status          string
	CheckedOutAt    time.Time
	DueAt           time.Time
	ReturnedAt      *time.Time
	ReturnCondition string
	DaysOverdue     int64
	LateFeeCents    int64
	Version         int64
}

func InitialLoan(id string) Loan { return Loan{ID: id} }

func EvolveLoan(state Loan, ev Event) Loan {
	switch e := ev.(type) {
	case eventsv1.CopyCheckedOut:
		state.ID = e.LoanID
		state.PatronID = e.PatronID
		state.CopyID = e.CopyID
		state.Status = StatusActive
		state.CheckedOutAt = e.CheckedOutAt
		state.DueAt = e.DueAt
	case eventsv1.CopyReturnedIntact:
		state.Status = StatusReturned
		state.ReturnCondition = ConditionIntact
		t := e.ReturnedAt
		state.ReturnedAt = &t
	case eventsv1.CopyReturnedDamaged:
		state.Status = StatusReturned
		state.ReturnCondition = ConditionDamaged
		t := e.ReturnedAt
		state.ReturnedAt = &t
	case eventsv1.LoanLateFeeIncurred:
		state.DaysOverdue = e.DaysOverdue
		state.LateFeeCents = e.AmountCents
	}
	state.Version++
	return state
}

func Checkout(state Loan, patronID, copyID, patronStatus, copyStatus string, activeCount int, now time.Time) ([]Event, error) {
	if state.Version > 0 {
		return nil, ErrCopyAlreadyCheckedOut
	}
	if patronStatus != "active" {
		return nil, ErrPatronNotEligible
	}
	if copyStatus != "available" {
		return nil, ErrCopyNotAvailable
	}
	if activeCount >= MaxActiveLoans {
		return nil, ErrMaxActiveLoansReached
	}
	ts := now.UTC()
	return []Event{eventsv1.CopyCheckedOut{
		LoanID:       state.ID,
		PatronID:     patronID,
		CopyID:       copyID,
		CheckedOutAt: ts,
		DueAt:        ts.Add(DefaultLoanDuration),
	}}, nil
}

func Return(state Loan, condition string, returnedAt time.Time) ([]Event, error) {
	if state.Version == 0 {
		return nil, ErrLoanNotFound
	}
	if state.Status != StatusActive {
		return nil, ErrLoanAlreadyReturned
	}
	cond := strings.ToLower(strings.TrimSpace(condition))
	ts := returnedAt.UTC()

	var events []Event
	switch cond {
	case ConditionIntact:
		events = append(events, eventsv1.CopyReturnedIntact{
			LoanID:     state.ID,
			PatronID:   state.PatronID,
			CopyID:     state.CopyID,
			ReturnedAt: ts,
		})
	case ConditionDamaged:
		events = append(events, eventsv1.CopyReturnedDamaged{
			LoanID:     state.ID,
			PatronID:   state.PatronID,
			CopyID:     state.CopyID,
			ReturnedAt: ts,
		})
	default:
		return nil, ErrInvalidReturnCondition
	}

	if ts.After(state.DueAt) {
		days := int64(math.Ceil(ts.Sub(state.DueAt).Hours() / 24.0))
		if days < 1 {
			days = 1
		}
		events = append(events, eventsv1.LoanLateFeeIncurred{
			LoanID:      state.ID,
			PatronID:    state.PatronID,
			CopyID:      state.CopyID,
			DaysOverdue: days,
			AmountCents: days * DailyLateFeeCents,
			Currency:    DefaultCurrency,
			AssessedAt:  ts,
		})
	}
	return events, nil
}
