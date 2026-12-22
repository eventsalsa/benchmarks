package commands

import "time"

// RegisterPatient is the published command to register a patient.
type RegisterPatient struct {
	PatientID    string
	FullName     string
	ContactInfo  string
	RegisteredAt time.Time
}
