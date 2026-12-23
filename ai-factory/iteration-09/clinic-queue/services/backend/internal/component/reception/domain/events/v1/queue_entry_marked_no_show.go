package v1

import "time"

// QueueEntryMarkedNoShow records a called patient failing to attend.
type QueueEntryMarkedNoShow struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	MarkedAt     time.Time `json:"marked_at"`
}
