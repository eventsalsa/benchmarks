package queries

import "time"

type GetConsultationPatient struct {
	PatientID string
}

type ConsultationPatientView struct {
	PatientID   string
	Status      string
	FullName    string
	DateOfBirth string
	Email       string
	Phone       string
	SyncedAt    time.Time
	ErasedAt    *time.Time
}
