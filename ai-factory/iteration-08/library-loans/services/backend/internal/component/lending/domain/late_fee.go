package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// LateFee is the late fee aggregate state.
type LateFee struct {
	FeeID       string
	CopyID      string
	PatronID    string
	ReturnRef   string
	DaysLate    int64
	AmountCents int64
	AssessedAt  time.Time
	Registered  bool
}

// LateFeeEvent is the sealed set of domain events emitted by the LateFee aggregate.
type LateFeeEvent interface {
	EventName() string
}

// IsRegistered reports whether the fee has already been assessed.
func (f LateFee) IsRegistered() bool {
	return f.Registered
}

// InitialLateFee returns the initial state for a fee stream that has not been assessed.
func InitialLateFee(id string) LateFee {
	return LateFee{FeeID: id}
}

// EvolveLateFee folds a LateFeeEvent into the current late fee state.
func EvolveLateFee(state LateFee, event LateFeeEvent) LateFee {
	switch ev := event.(type) {
	case v1.LateFeeAssessed:
		state.FeeID = ev.FeeID
		state.CopyID = ev.CopyID
		state.PatronID = ev.PatronID
		state.ReturnRef = ev.ReturnRef
		state.DaysLate = ev.DaysLate
		state.AmountCents = ev.AmountCents
		state.AssessedAt = ev.AssessedAt
		state.Registered = true
	}
	return state
}
