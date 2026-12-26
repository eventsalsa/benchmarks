package v1

import (
	"time"
	"uuid"
)

// ConsultationNotesRecorded is emitted when clinical notes are recorded for a consultation.
// Notes is encrypted at rest under the patient's erasable DEK.
type ConsultationNotesRecorded struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Notes          string    `json:"notes"`
	RecordedAt     time.Time `json:"recorded_at"`
}
