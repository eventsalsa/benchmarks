package commands

import "time"

// ReserveCopy is the public command contract for joining a reservation queue.
type ReserveCopy struct {
	CopyID        string
	ReservationID string
	PatronID      string
	ReservedAt    time.Time
}
