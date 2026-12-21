package v1

// ReservationPlaced records that a patron joined a copy's reservation queue.
type ReservationPlaced struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	Position      int64  `json:"position"`
	PlacedAt      string `json:"placed_at"`
}

// EventName returns the canonical event name.
func (ReservationPlaced) EventName() string { return "ReservationPlaced" }
