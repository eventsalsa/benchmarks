package v1

import (
	"time"
	"uuid"
)

// PatientMarkedNoShow is emitted when a called patient does not arrive.
type PatientMarkedNoShow struct {
	EntryID   uuid.UUID `json:"entry_id"`
	PatientID uuid.UUID `json:"patient_id"`
	MarkedAt  time.Time `json:"marked_at"`
}
