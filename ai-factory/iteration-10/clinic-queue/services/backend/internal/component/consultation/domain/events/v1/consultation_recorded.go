package v1

import (
	"time"
	"uuid"
)

// ConsultationRecorded is emitted when a clinician records clinical notes and diagnosis.
type ConsultationRecorded struct {
	ConsultationID   uuid.UUID `json:"consultation_id"`
	EntryID          uuid.UUID `json:"entry_id"`
	PatientID        uuid.UUID `json:"patient_id"`
	ClinicianID      string    `json:"clinician_id"`
	ClinicalNotes    string    `json:"clinical_notes"`
	DiagnosisSummary string    `json:"diagnosis_summary"`
	RecordedAt       time.Time `json:"recorded_at"`
}
