package v1

import "time"

// ClinicalNotesRecorded records clinical notes for an opened consultation.
type ClinicalNotesRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	Notes          string    `json:"notes"`
	RecordedAt     time.Time `json:"recorded_at"`
}
