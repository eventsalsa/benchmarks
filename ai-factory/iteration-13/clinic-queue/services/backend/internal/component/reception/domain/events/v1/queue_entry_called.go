package v1

import "time"

// QueueEntryCalled is emitted when the next waiting patient is called to a room.
type QueueEntryCalled struct {
	QueueID      string    `json:"queue_id"`
	EntryID      string    `json:"entry_id"`
	PatientID    string    `json:"patient_id"`
	TicketNumber string    `json:"ticket_number"`
	RoomCode     string    `json:"room_code"`
	CalledAt     time.Time `json:"called_at"`
}
