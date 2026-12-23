package v1

import "time"

// ConsultationPatientRegistered records reception patient details synchronized locally.
type ConsultationPatientRegistered struct {
	PatientID   string    `json:"patient_id"`
	FullName    string    `json:"full_name"`
	DateOfBirth string    `json:"date_of_birth"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	SyncedAt    time.Time `json:"synced_at"`
}
