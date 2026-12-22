package commands

import "time"

// StartConsultation is the published command to start a clinical consultation.
type StartConsultation struct {
	ConsultationID     string
	PatientID          string
	Room               string
	PatientDisplayName string
	StartedAt          time.Time
}
