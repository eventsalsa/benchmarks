package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CancelReservation is the domain command to cancel a reservation.
type CancelReservation struct {
	CopyID        string
	ReservationID string
	PatronID      string
	CancelledAt   time.Time
}

// DecideCancelReservation validates and decides events for CancelReservation.
func DecideCancelReservation(state Copy, cmd CancelReservation) ([]CopyEvent, error) {
	if !state.Exists() {
		return nil, ErrCopyNotFound
	}
	if containsString(state.CancelledReservationIDs, cmd.ReservationID) {
		return nil, nil
	}
	ownerID, found := reservationOwner(state, cmd.ReservationID)
	if !found {
		return nil, ErrReservationNotFound
	}
	if ownerID != cmd.PatronID {
		return nil, ErrNotReservationOwner
	}
	return []CopyEvent{v1.ReservationCancelled{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		CancelledAt:   cmd.CancelledAt,
	}}, nil
}

func reservationOwner(state Copy, reservationID string) (string, bool) {
	for _, reservation := range state.Reservations {
		if reservation.ReservationID == reservationID {
			return reservation.PatronID, true
		}
	}
	if state.ReadyReservationID == reservationID {
		return state.ReadyPatronID, true
	}
	return "", false
}
