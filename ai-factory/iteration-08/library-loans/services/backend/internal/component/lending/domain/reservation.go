package domain

import "time"

// Reservation is a queued or ready hold on a checked-out or reserved copy.
type Reservation struct {
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	ReservedAt    time.Time `json:"reserved_at"`
	QueuePosition int64     `json:"queue_position"`
}
