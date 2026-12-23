package commands

import "time"

type RegisterConsultationPatient struct {
	PatientID   string
	FullName    string
	DateOfBirth string
	Email       string
	Phone       string
	SyncedAt    time.Time
}
