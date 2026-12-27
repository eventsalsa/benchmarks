package eventsv1

import "time"

// ConsultationOutcomeRecorded is emitted when a clinician records an outcome code and optional summary.
type ConsultationOutcomeRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ClinicianID    string    `json:"clinician_id"`
	OutcomeCode    string    `json:"outcome_code"`
	OutcomeSummary *string   `json:"outcome_summary,omitempty"`
	RecordedAt     time.Time `json:"recorded_at"`
}
