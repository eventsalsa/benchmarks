package domain

import (
	"strings"
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type CancelReservation struct {
	CopyID        string
	ReservationID string
	PatronID      string
	CancelledAt   time.Time
}

func DecideCancelReservation(state Copy, cmd CancelReservation) ([]Event, error) {
	if strings.TrimSpace(cmd.ReservationID) == "" {
		return nil, ErrInvalidReservationID
	}
	if strings.TrimSpace(cmd.CopyID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		cmd.CancelledAt.IsZero() {
		return nil, ErrInvalidReservation
	}
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	record, exists := state.Reservations[cmd.ReservationID]
	if !exists {
		return nil, ErrReservationNotFound
	}
	if record.PatronID != cmd.PatronID {
		return nil, ErrReservationNotOwned
	}
	if record.Status == ReservationStatusCancelled || record.Status == ReservationStatusFulfilled {
		return nil, nil
	}
	return []Event{eventsv1.ReservationCancelled{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		CancelledAt:   formatEventTime(cmd.CancelledAt),
	}}, nil
}
