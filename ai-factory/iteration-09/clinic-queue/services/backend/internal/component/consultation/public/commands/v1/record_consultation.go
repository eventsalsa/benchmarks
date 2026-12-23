package commands

import "time"

type RecordConsultation struct {
	ConsultationID string
	PatientID      string
	ClinicianID    string
	Notes          string
	Diagnosis      string
	RecordedAt     time.Time
}
