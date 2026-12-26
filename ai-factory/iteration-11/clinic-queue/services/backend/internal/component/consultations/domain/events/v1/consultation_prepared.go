package eventsv1

import (
	"time"
	"uuid"
)

// ConsultationPrepared records preparation of a consultation when a patient is called.
type ConsultationPrepared struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	EntryID        uuid.UUID `json:"entry_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	Room           string    `json:"room"`
	PreparedAt     time.Time `json:"prepared_at"`
}
