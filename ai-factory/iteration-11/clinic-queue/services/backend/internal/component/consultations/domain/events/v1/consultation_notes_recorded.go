package eventsv1

import (
	"time"
	"uuid"
)

// ConsultationNotesRecorded records encrypted clinical notes and optional outcome.
type ConsultationNotesRecorded struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Notes          string    `json:"notes"`
	Outcome        string    `json:"outcome"`
	RecordedAt     time.Time `json:"recorded_at"`
}
