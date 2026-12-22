package v1

import "time"

// PatientContactUpdated records a corrected contact channel for an existing patient.
type PatientContactUpdated struct {
	PatientID   string    `json:"patient_id"`
	ContactInfo string    `json:"contact_info"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (PatientContactUpdated) isReceptionEvent() {}
