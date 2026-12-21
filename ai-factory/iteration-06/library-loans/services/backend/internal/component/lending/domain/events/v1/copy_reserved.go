package events

type CopyReserved struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	QueuePosition int64  `json:"queue_position"`
	ReservedAt    string `json:"reserved_at"`
}

func (CopyReserved) EventName() string { return "CopyReserved" }
