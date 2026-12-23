package v1

import "time"

// PatientRegistered records a newly registered patient.
type PatientRegistered struct {
	PatientID    string    `json:"patient_id"`
	FullName     string    `json:"full_name"`
	DateOfBirth  string    `json:"date_of_birth"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	RegisteredAt time.Time `json:"registered_at"`
}
