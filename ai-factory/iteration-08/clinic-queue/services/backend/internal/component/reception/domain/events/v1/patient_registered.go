package v1

import "time"

// PatientRegistered records the registration of a patient and their encrypted personal data.
type PatientRegistered struct {
	PatientID    string    `json:"patient_id"`
	FullName     string    `json:"full_name"`
	ContactInfo  string    `json:"contact_info"`
	RegisteredAt time.Time `json:"registered_at"`
}

func (PatientRegistered) isReceptionEvent() {}
