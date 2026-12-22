package domain

import (
	"math"
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ReturnCopy is the domain command to return a checked-out copy.
type ReturnCopy struct {
	CopyID     string
	PatronID   string
	ReturnRef  string
	ReturnedAt time.Time
}

// DecideReturnCopy validates and decides events for ReturnCopy.
func DecideReturnCopy(state Copy, cmd ReturnCopy) ([]CopyEvent, error) {
	if !state.Exists() {
		return nil, ErrCopyNotFound
	}
	if state.Status == CopyStatusAvailable && state.LastReturnRef == cmd.ReturnRef {
		return nil, nil
	}
	if state.Status != CopyStatusCheckedOut {
		return nil, ErrCopyNotCheckedOut
	}
	if state.BorrowerPatronID != cmd.PatronID {
		return nil, ErrNotBorrower
	}
	if !cmd.ReturnedAt.After(state.DueAt) {
		events := []CopyEvent{v1.LoanReturnedOnTime{
			CopyID:      cmd.CopyID,
			PatronID:    cmd.PatronID,
			CheckoutRef: state.CheckoutRef,
			ReturnRef:   cmd.ReturnRef,
			ReturnedAt:  cmd.ReturnedAt,
		}}
		return appendReservationReady(state, events, cmd.ReturnedAt), nil
	}
	daysLate := int64(math.Ceil(cmd.ReturnedAt.Sub(state.DueAt).Hours() / 24))
	if daysLate < 1 {
		daysLate = 1
	}
	feeCents := daysLate * state.DailyLateFeeCents
	events := []CopyEvent{v1.LoanReturnedLate{
		CopyID:      cmd.CopyID,
		PatronID:    cmd.PatronID,
		CheckoutRef: state.CheckoutRef,
		ReturnRef:   cmd.ReturnRef,
		ReturnedAt:  cmd.ReturnedAt,
		DueAt:       state.DueAt,
		DaysLate:    daysLate,
		FeeCents:    feeCents,
	}}
	return appendReservationReady(state, events, cmd.ReturnedAt), nil
}

func appendReservationReady(state Copy, events []CopyEvent, readyAt time.Time) []CopyEvent {
	if len(state.Reservations) == 0 {
		return events
	}
	head := state.Reservations[0]
	return append(events, v1.ReservationReady{
		CopyID:        state.CopyID,
		ReservationID: head.ReservationID,
		PatronID:      head.PatronID,
		ReadyAt:       readyAt,
	})
}
