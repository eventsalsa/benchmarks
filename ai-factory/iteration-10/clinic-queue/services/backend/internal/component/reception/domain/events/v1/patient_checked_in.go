package v1

import (
	"time"
	"uuid"
)

// PatientCheckedIn is emitted when a patient enters the clinic queue.
type PatientCheckedIn struct {
	EntryID      uuid.UUID `json:"entry_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	QueueNumber  string    `json:"queue_number"`
	TriageReason string    `json:"triage_reason"`
	Priority     string    `json:"priority"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
