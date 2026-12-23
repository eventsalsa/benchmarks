package v2

import "time"

// PatientCalled records that a waiting queue entry was called, including its urgency priority.
type PatientCalled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	CalledAt     time.Time `json:"called_at"`
	Priority     string    `json:"priority"`
}
