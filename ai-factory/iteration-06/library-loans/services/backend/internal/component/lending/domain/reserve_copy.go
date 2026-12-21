package domain

import (
	"strings"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type ReserveCopy struct {
	CopyID        string
	ReservationID string
	PatronID      string
	ReservedAt    time.Time
}

func DecideReserveCopy(state Copy, cmd ReserveCopy) ([]Event, error) {
	if strings.TrimSpace(cmd.CopyID) == "" ||
		strings.TrimSpace(cmd.ReservationID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		cmd.ReservedAt.IsZero() {
		return nil, ErrInvalidReservation
	}
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	if _, exists := state.Reservations[cmd.ReservationID]; exists {
		return nil, nil
	}
	for _, record := range state.Reservations {
		if record.PatronID == cmd.PatronID && record.IsActive() {
			return nil, nil
		}
	}
	if state.ActiveLoanID != "" {
		active := state.Loans[state.ActiveLoanID]
		if active.PatronID == cmd.PatronID {
			return nil, ErrPatronAlreadyHoldsLoan
		}
	}
	activeCount := int64(0)
	for _, record := range state.Reservations {
		if record.IsActive() {
			activeCount++
		}
	}
	return []Event{eventsv1.CopyReserved{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		QueuePosition: activeCount + 1,
		ReservedAt:    formatEventTime(cmd.ReservedAt),
	}}, nil
}
