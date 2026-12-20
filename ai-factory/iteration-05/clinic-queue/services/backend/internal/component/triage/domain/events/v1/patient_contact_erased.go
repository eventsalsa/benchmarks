package v1

import "time"

type PatientContactErased struct {
	TicketID  string    `json:"ticket_id"`
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}
