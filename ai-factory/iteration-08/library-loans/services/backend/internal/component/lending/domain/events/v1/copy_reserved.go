package v1

import "time"

// CopyReserved records that a patron joined the reservation queue for a copy.
type CopyReserved struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	ReservedAt    time.Time `json:"reserved_at"`
	QueuePosition int64     `json:"queue_position"`
}

// EventName returns the canonical domain event name.
func (CopyReserved) EventName() string { return "CopyReserved" }
