// Package eventsv2 defines version 2 domain events for consultations.
package eventsv2

import "time"

// ConsultationPrepared is emitted when a called patient triggers consultation preparation.
type ConsultationPrepared struct {
	ConsultationID string    `json:"consultation_id"`
	QueueEntryID   string    `json:"queue_entry_id"`
	PatientID      string    `json:"patient_id"`
	CalledBy       string    `json:"called_by"`
	CalledAt       time.Time `json:"called_at"`
	TriagePriority *string   `json:"triage_priority,omitempty"`
}
