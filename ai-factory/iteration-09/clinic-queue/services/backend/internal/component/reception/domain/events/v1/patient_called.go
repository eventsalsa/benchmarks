package v1

import "time"

// PatientCalled records staff calling a waiting queue entry.
type PatientCalled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	CalledAt     time.Time `json:"called_at"`
}
