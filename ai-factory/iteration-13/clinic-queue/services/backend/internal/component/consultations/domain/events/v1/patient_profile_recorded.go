package v1

import "time"

// PatientProfileRecorded is emitted when consultations records a patient's profile from reception.
type PatientProfileRecorded struct {
	PatientID   string    `json:"patient_id"`
	FullName    string    `json:"full_name"`
	DateOfBirth string    `json:"date_of_birth"`
	RecordedAt  time.Time `json:"recorded_at"`
}
