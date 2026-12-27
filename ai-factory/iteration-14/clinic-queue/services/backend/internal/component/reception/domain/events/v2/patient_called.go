// Package eventsv2 defines version 2 domain events for reception.
package eventsv2

import "time"

// PatientCalled is emitted when a clinician calls the next waiting patient with its current triage priority.
type PatientCalled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	CalledBy     string    `json:"called_by"`
	CalledAt     time.Time `json:"called_at"`
	Priority     string    `json:"priority"`
}
