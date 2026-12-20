package v1

import "time"

type PatientCheckedIn struct {
	TicketID     string    `json:"ticket_id"`
	PatientID    string    `json:"patient_id"`
	PatientName  string    `json:"patient_name"`
	ContactPhone string    `json:"contact_phone"`
	Complaint    string    `json:"complaint"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
