package queries

import (
	"time"
	"uuid"
)

type GetConsultationV1 struct {
	ConsultationID uuid.UUID
}

type ListConsultationsV1 struct {
	EntryID   *uuid.UUID
	PatientID *uuid.UUID
}

type ConsultationDTO struct {
	ConsultationID   uuid.UUID
	EntryID          uuid.UUID
	PatientID        uuid.UUID
	Room             string
	TriageReason     string
	ClinicianID      string
	ClinicalNotes    string
	DiagnosisSummary string
	Status           string
	OpenedAt         time.Time
	RecordedAt       *time.Time
	ErasedAt         *time.Time
}
