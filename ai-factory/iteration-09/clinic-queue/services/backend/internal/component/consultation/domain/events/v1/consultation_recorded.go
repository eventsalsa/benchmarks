package v1

import "time"

// ConsultationRecorded records a clinician consultation for a patient.
type ConsultationRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ClinicianID    string    `json:"clinician_id"`
	Notes          string    `json:"notes"`
	Diagnosis      string    `json:"diagnosis"`
	RecordedAt     time.Time `json:"recorded_at"`
}
