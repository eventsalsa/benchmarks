package v2

import "time"

// QueueEntryCalled is emitted when the next waiting patient is called to a room (v2 carries optional priority).
// Historical v1 events upcast with Priority left nil (never synthesizing "normal").
type QueueEntryCalled struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	RoomCode     string    `json:"room_code"`
	Priority     *string   `json:"priority,omitempty"`
	CalledAt     time.Time `json:"called_at"`
}
