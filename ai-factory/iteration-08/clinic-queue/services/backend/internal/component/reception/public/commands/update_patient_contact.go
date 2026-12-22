package commands

import "time"

// UpdatePatientContact is the published command to update a patient's contact channel.
type UpdatePatientContact struct {
	PatientID   string
	ContactInfo string
	UpdatedAt   time.Time
}
