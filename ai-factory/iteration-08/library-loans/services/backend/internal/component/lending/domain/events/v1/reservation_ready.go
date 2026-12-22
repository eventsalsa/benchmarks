package v1

import "time"

// ReservationReady records that the head reservation became ready to claim after a return.
type ReservationReady struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	ReadyAt       time.Time `json:"ready_at"`
}

// EventName returns the canonical domain event name.
func (ReservationReady) EventName() string { return "ReservationReady" }
