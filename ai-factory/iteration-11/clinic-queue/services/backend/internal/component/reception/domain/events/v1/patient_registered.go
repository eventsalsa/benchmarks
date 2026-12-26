package eventsv1

import (
	"time"
	"uuid"
)

// PatientRegistered records registration of a new clinic patient.
type PatientRegistered struct {
	PatientID    uuid.UUID `json:"patient_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	DateOfBirth  string    `json:"date_of_birth"`
	RegisteredAt time.Time `json:"registered_at"`
}
