package queries

import (
	"errors"
	"time"
)

var ErrConsultationNotFound = errors.New("consultation not found")

type GetConsultation struct {
	ConsultationID string
}

type ConsultationView struct {
	ConsultationID      string     `json:"consultation_id"`
	TicketID            string     `json:"ticket_id"`
	PatientID           string     `json:"patient_id"`
	Priority            string     `json:"priority"`
	StartedAt           time.Time  `json:"started_at"`
	Status              string     `json:"status"`
	AssignedPhysicianID string     `json:"assigned_physician_id"`
	PhysicianID         string     `json:"physician_id"`
	Disposition         string     `json:"disposition"`
	CompletedAt         *time.Time `json:"completed_at"`
}
