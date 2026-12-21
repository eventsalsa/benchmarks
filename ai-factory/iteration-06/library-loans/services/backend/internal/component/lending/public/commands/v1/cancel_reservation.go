package commands

import "time"

type CancelReservation struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	CancelledAt   time.Time `json:"cancelled_at"`
}
