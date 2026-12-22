package commands

import "time"

// CancelReservation is the public command contract for cancelling a reservation.
type CancelReservation struct {
	CopyID        string
	ReservationID string
	PatronID      string
	CancelledAt   time.Time
}
