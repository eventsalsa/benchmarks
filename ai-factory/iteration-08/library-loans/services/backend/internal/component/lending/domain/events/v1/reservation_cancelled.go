package v1

import "time"

// ReservationCancelled records that a patron cancelled a reservation.
type ReservationCancelled struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	CancelledAt   time.Time `json:"cancelled_at"`
}

// EventName returns the canonical domain event name.
func (ReservationCancelled) EventName() string { return "ReservationCancelled" }
