package v1

import (
	"time"
	"uuid"
)

// PatientRegistered is emitted when a new patient is registered.
type PatientRegistered struct {
	PatientID    uuid.UUID `json:"patient_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	DateOfBirth  string    `json:"date_of_birth"`
	RegisteredAt time.Time `json:"registered_at"`
}
