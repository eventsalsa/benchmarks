// Package v1 holds immutable v1 domain events for the reception bounded context.
package v1

import (
	"time"
	"uuid"
)

// PatientRegistered is emitted when a new patient is registered.
// FullName, Email, and Phone are encrypted at rest with the patient's erasable DEK.
type PatientRegistered struct {
	PatientID    uuid.UUID `json:"patient_id"`
	FullName     string    `json:"full_name"`
	Email        *string   `json:"email,omitempty"`
	Phone        *string   `json:"phone,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
}
