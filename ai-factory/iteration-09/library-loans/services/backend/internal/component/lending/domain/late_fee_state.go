package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

// LateFeeState is the current state of a late fee aggregate keyed by loan_id.
type LateFeeState struct {
	ID          string
	Exists      bool
	PatronID    string
	AmountCents int64
	OverdueDays int64
	AssessedAt  time.Time
}

func InitialLateFee(id string) LateFeeState {
	return LateFeeState{ID: id}
}

func EvolveLateFee(state LateFeeState, event eventsv1.Event) LateFeeState {
	if ev, ok := event.(eventsv1.LateFeeAssessed); ok {
		state.Exists = true
		state.PatronID = ev.PatronID
		state.AmountCents = ev.AmountCents
		state.OverdueDays = ev.OverdueDays
		state.AssessedAt = ev.AssessedAt
	}
	return state
}
