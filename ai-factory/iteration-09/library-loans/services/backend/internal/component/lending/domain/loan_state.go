package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type LoanStatus string

const (
	LoanStatusActive   LoanStatus = "active"
	LoanStatusReturned LoanStatus = "returned"
)

// LoanState is the current state of a loan aggregate.
type LoanState struct {
	ID           string
	Exists       bool
	CopyID       string
	PatronID     string
	CheckedOutAt time.Time
	DueAt        time.Time
	Status       LoanStatus
	ReturnedAt   time.Time
	Condition    string
	OverdueDays  int64
	LateFeeCents int64
}

func InitialLoan(id string) LoanState {
	return LoanState{ID: id}
}

func EvolveLoan(state LoanState, event eventsv1.Event) LoanState {
	switch ev := event.(type) {
	case eventsv1.LoanCheckedOut:
		state.Exists = true
		state.CopyID = ev.CopyID
		state.PatronID = ev.PatronID
		state.CheckedOutAt = ev.CheckedOutAt
		state.DueAt = ev.DueAt
		state.Status = LoanStatusActive
	case eventsv1.LoanReturned:
		state.Status = LoanStatusReturned
		state.ReturnedAt = ev.ReturnedAt
		state.Condition = ev.Condition
		state.OverdueDays = ev.OverdueDays
		state.LateFeeCents = ev.LateFeeCents
	}
	return state
}
