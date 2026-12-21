package events

type ReservationReady struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	ReadyAt       string `json:"ready_at"`
}

func (ReservationReady) EventName() string { return "ReservationReady" }
