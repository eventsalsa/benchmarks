package v1

import "time"

type ConsultationStarted struct {
	ConsultationID string    `json:"consultation_id"`
	TicketID       string    `json:"ticket_id"`
	PatientID      string    `json:"patient_id"`
	Priority       string    `json:"priority"`
	StartedAt      time.Time `json:"started_at"`
}
