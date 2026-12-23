package queries

import "time"

type ListPatientConsultations struct {
	PatientID string
}

type ConsultationSummaryView struct {
	ConsultationID string
	PatientID      string
	ClinicianID    string
	RecordedAt     time.Time
}
