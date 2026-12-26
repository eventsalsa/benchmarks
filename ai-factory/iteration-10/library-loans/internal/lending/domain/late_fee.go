package domain

import (
	"strings"
	"time"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type LateFeeStatus string

const (
	LateFeeStatusUnknown LateFeeStatus = ""
	LateFeeStatusUnpaid  LateFeeStatus = "unpaid"
	LateFeeStatusPaid    LateFeeStatus = "paid"
)

type LateFeeState struct {
	ID          string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AmountCents int64
	Status      LateFeeStatus
	AssessedAt  time.Time
	PaidAt      *time.Time
	Version     int64
}

func InitialLateFee(id string) LateFeeState {
	return LateFeeState{ID: id}
}

func EvolveLateFee(state LateFeeState, event any) LateFeeState {
	switch ev := event.(type) {
	case eventsv1.LateFeeAssessed:
		state.ID = ev.LateFeeID
		state.LoanID = ev.LoanID
		state.PatronID = ev.PatronID
		state.OverdueDays = ev.OverdueDays
		state.AmountCents = ev.AmountCents
		state.Status = LateFeeStatusUnpaid
		state.AssessedAt = ev.AssessedAt
		state.PaidAt = nil
		state.Version++
	case eventsv1.LateFeePaid:
		paidAt := ev.PaidAt
		state.Status = LateFeeStatusPaid
		state.PaidAt = &paidAt
		state.Version++
	}
	return state
}

type AssessLateFee struct {
	LateFeeID   string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AmountCents int64
	AssessedAt  time.Time
}

func DecideAssessLateFee(state LateFeeState, cmd AssessLateFee) ([]any, error) {
	feeID := strings.TrimSpace(cmd.LateFeeID)
	loanID := strings.TrimSpace(cmd.LoanID)
	patronID := strings.TrimSpace(cmd.PatronID)
	if feeID == "" || loanID == "" || patronID == "" || cmd.OverdueDays <= 0 {
		return nil, ErrInvalidLateFeeInput
	}
	expectedCents := CalculateLateFeeCents(cmd.OverdueDays)
	if cmd.AmountCents != expectedCents {
		return nil, ErrInvalidLateFeeInput
	}
	if state.Status != LateFeeStatusUnknown {
		return nil, nil
	}
	return []any{eventsv1.LateFeeAssessed{
		LateFeeID:   feeID,
		LoanID:      loanID,
		PatronID:    patronID,
		OverdueDays: cmd.OverdueDays,
		AmountCents: expectedCents,
		AssessedAt:  cmd.AssessedAt.UTC(),
	}}, nil
}

type PayLateFee struct {
	LateFeeID string
	PaidAt    time.Time
}

func DecidePayLateFee(state LateFeeState, cmd PayLateFee) ([]any, error) {
	if state.Status == LateFeeStatusUnknown {
		return nil, ErrLateFeeNotFound
	}
	if state.Status == LateFeeStatusPaid {
		return nil, nil
	}
	return []any{eventsv1.LateFeePaid{
		LateFeeID: state.ID,
		LoanID:    state.LoanID,
		PaidAt:    cmd.PaidAt.UTC(),
	}}, nil
}
