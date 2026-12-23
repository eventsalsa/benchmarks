package queries

import "time"

type GetConsultation struct {
	ConsultationID string
}

type ConsultationView struct {
	ConsultationID string
	PatientID      string
	ClinicianID    string
	Notes          string
	Diagnosis      string
	RecordedAt     time.Time
	Status         string
}
