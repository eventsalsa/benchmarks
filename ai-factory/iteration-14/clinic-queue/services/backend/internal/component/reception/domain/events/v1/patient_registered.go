// Package eventsv1 defines immutable version 1 domain events for reception.
package eventsv1

import "time"

// PatientRegistered is emitted when a new patient is registered.
type PatientRegistered struct {
	PatientID    string    `json:"patient_id"`
	FullName     string    `json:"full_name"`
	DateOfBirth  string    `json:"date_of_birth"`
	ContactPhone string    `json:"contact_phone"`
	ContactEmail *string   `json:"contact_email,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
}
