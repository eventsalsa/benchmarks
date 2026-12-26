package v1

import (
	"time"
	"uuid"
)

// ConsultationOutcomeRecorded is emitted when a consultation outcome code and summary are recorded.
// Summary is encrypted at rest under the patient's erasable DEK.
type ConsultationOutcomeRecorded struct {
	ConsultationID uuid.UUID `json:"consultation_id"`
	PatientID      uuid.UUID `json:"patient_id"`
	OutcomeCode    string    `json:"outcome_code"`
	Summary        string    `json:"summary"`
	RecordedAt     time.Time `json:"recorded_at"`
}
