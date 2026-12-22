package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ReserveCopy is the domain command to join the reservation queue for a copy.
type ReserveCopy struct {
	CopyID        string
	ReservationID string
	PatronID      string
	ReservedAt    time.Time
}

// DecideReserveCopy validates and decides events for ReserveCopy.
func DecideReserveCopy(state Copy, cmd ReserveCopy) ([]CopyEvent, error) {
	if !state.Exists() {
		return nil, ErrCopyNotFound
	}
	if state.ReadyReservationID == cmd.ReservationID || hasQueuedReservation(state, cmd.ReservationID) {
		return nil, nil
	}
	if state.Status == CopyStatusAvailable {
		return nil, ErrCopyAvailableForCheckout
	}
	if hasActiveReservationForPatron(state, cmd.PatronID) {
		return nil, ErrReservationAlreadyActive
	}
	return []CopyEvent{v1.CopyReserved{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		ReservedAt:    cmd.ReservedAt,
		QueuePosition: int64(len(state.Reservations) + 1),
	}}, nil
}

func hasQueuedReservation(state Copy, reservationID string) bool {
	for _, reservation := range state.Reservations {
		if reservation.ReservationID == reservationID {
			return true
		}
	}
	return false
}

func hasActiveReservationForPatron(state Copy, patronID string) bool {
	if state.ReadyPatronID == patronID {
		return true
	}
	for _, reservation := range state.Reservations {
		if reservation.PatronID == patronID {
			return true
		}
	}
	return false
}
