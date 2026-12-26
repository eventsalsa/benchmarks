package v1

import (
	"time"
	"uuid"
)

// ConsultationOpened is emitted when a called patient opens a consultation case.
type ConsultationOpened struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	EntryID        uuid.UUID `json:"entry_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Room           string    `json:"room"`
	TriageReason   string    `json:"triage_reason"`
	OpenedAt       time.Time `json:"opened_at"`
}
