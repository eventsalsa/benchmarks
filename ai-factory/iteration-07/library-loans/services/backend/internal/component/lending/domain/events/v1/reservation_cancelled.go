package v1

// ReservationCancelled records that a queued or ready reservation was cancelled.
type ReservationCancelled struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	CancelledAt   string `json:"cancelled_at"`
}

// EventName returns the canonical event name.
func (ReservationCancelled) EventName() string { return "ReservationCancelled" }
