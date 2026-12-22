package queries

import "time"

// ReservationEntry is the read model view of a copy reservation.
type ReservationEntry struct {
	ReservationID string
	CopyID        string
	PatronID      string
	Status        string
	QueuePosition int64
	ReservedAt    time.Time
	UpdatedAt     time.Time
}
