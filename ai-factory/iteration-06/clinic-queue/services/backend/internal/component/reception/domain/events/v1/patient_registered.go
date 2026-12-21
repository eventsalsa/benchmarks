package v1

import "time"

// PatientRegistered records that a patient was registered at reception.
type PatientRegistered struct {
	PatientID    string    `json:"patient_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	RegisteredAt time.Time `json:"registered_at"`
}
