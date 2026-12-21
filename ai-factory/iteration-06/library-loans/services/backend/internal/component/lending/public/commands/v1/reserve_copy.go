package commands

import "time"

type ReserveCopy struct {
	CopyID        string    `json:"copy_id"`
	ReservationID string    `json:"reservation_id"`
	PatronID      string    `json:"patron_id"`
	ReservedAt    time.Time `json:"reserved_at"`
}
