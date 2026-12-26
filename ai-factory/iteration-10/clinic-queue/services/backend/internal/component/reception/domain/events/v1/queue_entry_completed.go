package v1

import (
	"time"
	"uuid"
)

// QueueEntryCompleted is emitted when a consultation completes a called queue entry.
type QueueEntryCompleted struct {
	EntryID        uuid.UUID `json:"entry_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	ConsultationID uuid.UUID `json:"consultation_id"`
	CompletedAt    time.Time `json:"completed_at"`
}
