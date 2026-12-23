package commands

import "time"

type EraseConsultationPatient struct {
	PatientID string
	ErasedAt  time.Time
}
