package v1

// ReservationReady records that the earliest queued reservation was promoted
// to ready after a copy return.
type ReservationReady struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	ReadyAt       string `json:"ready_at"`
}

// EventName returns the canonical event name.
func (ReservationReady) EventName() string { return "ReservationReady" }
