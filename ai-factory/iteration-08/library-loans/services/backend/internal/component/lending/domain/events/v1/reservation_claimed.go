package v1

import "time"

// ReservationClaimed records that the ready reservation holder checked out the copy.
type ReservationClaimed struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	ClaimedAt     time.Time `json:"claimed_at"`
}

// EventName returns the canonical domain event name.
func (ReservationClaimed) EventName() string { return "ReservationClaimed" }
