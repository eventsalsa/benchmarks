package v1

import "time"

// PatientCalled records that the earliest waiting visit was called into a room.
// It carries only opaque identifiers and room metadata.
type PatientCalled struct {
	ClinicID  string    `json:"clinic_id"`
	VisitID   string    `json:"visit_id"`
	PatientID string    `json:"patient_id"`
	Room      string    `json:"room"`
	CalledAt  time.Time `json:"called_at"`
}
