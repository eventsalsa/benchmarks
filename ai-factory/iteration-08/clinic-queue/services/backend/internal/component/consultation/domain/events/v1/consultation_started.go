package v1

import "time"

// ConsultationStarted records the start of a clinical consultation for a called patient.
type ConsultationStarted struct {
	ConsultationID     string    `json:"consultation_id"`
	PatientID          string    `json:"patient_id"`
	Room               string    `json:"room"`
	PatientDisplayName string    `json:"patient_display_name"`
	StartedAt          time.Time `json:"started_at"`
}

func (ConsultationStarted) isConsultationEvent() {}
