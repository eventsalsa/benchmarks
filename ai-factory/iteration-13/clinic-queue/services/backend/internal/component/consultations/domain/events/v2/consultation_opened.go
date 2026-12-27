package v2

import "time"

// ConsultationOpened is emitted when a queue entry is called and a pending consultation is opened (v2 carries optional triage priority).
// Historical v1 events upcast with TriagePriority left nil (never synthesizing "normal").
type ConsultationOpened struct {
	ConsultationID string    `json:"consultation_id"`
	QueueID        string    `json:"queue_id"`
	EntryID        string    `json:"entry_id"`
	PatientID      string    `json:"patient_id"`
	TicketNumber   string    `json:"ticket_number"`
	RoomCode       string    `json:"room_code"`
	TriagePriority *string   `json:"triage_priority,omitempty"`
	OpenedAt       time.Time `json:"opened_at"`
}
