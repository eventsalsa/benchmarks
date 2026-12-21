package events

type ReservationCancelled struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	CancelledAt   string `json:"cancelled_at"`
}

func (ReservationCancelled) EventName() string { return "ReservationCancelled" }
