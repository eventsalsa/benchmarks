package eventsv1

import "time"

// PatientCalled is emitted when a clinician calls the next waiting patient.
type PatientCalled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	CalledBy     string    `json:"called_by"`
	CalledAt     time.Time `json:"called_at"`
}
