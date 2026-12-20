package commands

import (
	"errors"
	"time"
)

var (
	ErrInvalidCheckIn       = errors.New("invalid check-in")
	ErrTicketAlreadyExists  = errors.New("ticket already checked in with different patient or complaint")
	ErrPatientContactErased = errors.New("patient contact already erased")
)

type CheckInPatient struct {
	TicketID     string    `json:"ticket_id"`
	PatientID    string    `json:"patient_id"`
	PatientName  string    `json:"patient_name"`
	ContactPhone string    `json:"contact_phone"`
	Complaint    string    `json:"complaint"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
