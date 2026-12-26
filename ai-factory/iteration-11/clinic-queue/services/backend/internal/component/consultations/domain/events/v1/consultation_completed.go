package eventsv1

import (
	"time"
	"uuid"
)

// ConsultationCompleted records completion of a consultation with its final outcome.
type ConsultationCompleted struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	EntryID        uuid.UUID `json:"entry_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Outcome        string    `json:"outcome"`
	CompletedAt    time.Time `json:"completed_at"`
}
