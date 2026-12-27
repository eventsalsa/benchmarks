package v1

import "time"

// ConsultationNotesRecorded is emitted when clinical notes are recorded for an active consultation.
type ConsultationNotesRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ClinicalNotes  string    `json:"clinical_notes"`
	OutcomeCode    *string   `json:"outcome_code,omitempty"`
	OutcomeSummary *string   `json:"outcome_summary,omitempty"`
	RecordedAt     time.Time `json:"recorded_at"`
}
