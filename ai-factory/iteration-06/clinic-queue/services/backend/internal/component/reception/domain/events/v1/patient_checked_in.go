package v1

import "time"

// PatientCheckedIn records that a patient visit joined a clinic waiting queue.
type PatientCheckedIn struct {
	ClinicID    string    `json:"clinic_id"`
	VisitID     string    `json:"visit_id"`
	PatientID   string    `json:"patient_id"`
	CheckedInAt time.Time `json:"checked_in_at"`
}
