package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// AssessLateFee is the domain command to assess a late fee.
type AssessLateFee struct {
	FeeID       string
	CopyID      string
	PatronID    string
	ReturnRef   string
	DaysLate    int64
	AmountCents int64
	AssessedAt  time.Time
}

// DecideAssessLateFee validates and decides events for AssessLateFee.
func DecideAssessLateFee(state LateFee, cmd AssessLateFee) ([]LateFeeEvent, error) {
	if cmd.DaysLate <= 0 {
		return nil, ErrInvalidDaysLate
	}
	if cmd.AmountCents < 0 {
		return nil, ErrInvalidLateFeeAmount
	}
	if state.IsRegistered() {
		return nil, nil
	}
	return []LateFeeEvent{v1.LateFeeAssessed{
		FeeID:       cmd.FeeID,
		CopyID:      cmd.CopyID,
		PatronID:    cmd.PatronID,
		ReturnRef:   cmd.ReturnRef,
		DaysLate:    cmd.DaysLate,
		AmountCents: cmd.AmountCents,
		AssessedAt:  cmd.AssessedAt,
	}}, nil
}
