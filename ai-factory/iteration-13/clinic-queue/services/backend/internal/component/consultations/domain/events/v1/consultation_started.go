package v1

import "time"

// ConsultationStarted is emitted when a clinician starts a pending consultation.
type ConsultationStarted struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ClinicianID    string    `json:"clinician_id"`
	StartedAt      time.Time `json:"started_at"`
}
