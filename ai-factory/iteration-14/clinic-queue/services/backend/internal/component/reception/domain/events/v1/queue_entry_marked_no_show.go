package eventsv1

import "time"

// QueueEntryMarkedNoShow is emitted when a called queue entry is marked no-show.
type QueueEntryMarkedNoShow struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	MarkedAt     time.Time `json:"marked_at"`
}
