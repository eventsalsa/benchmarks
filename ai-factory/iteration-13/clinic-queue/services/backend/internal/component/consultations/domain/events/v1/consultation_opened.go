package v1

import "time"

// ConsultationOpened is emitted when a queue entry is called and a pending consultation is opened.
type ConsultationOpened struct {
	ConsultationID string    `json:"consultation_id"`
	QueueID        string    `json:"queue_id"`
	EntryID        string    `json:"entry_id"`
	PatientID      string    `json:"patient_id"`
	TicketNumber   string    `json:"ticket_number"`
	RoomCode       string    `json:"room_code"`
	OpenedAt       time.Time `json:"opened_at"`
}
