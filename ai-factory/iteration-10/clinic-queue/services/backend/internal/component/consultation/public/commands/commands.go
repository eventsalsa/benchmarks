package commands

import (
	"time"
	"uuid"
)

type OpenConsultationV1 struct {
	ConsultationID uuid.UUID
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	Room           string
	TriageReason   string
	OpenedAt       time.Time
}

type RecordConsultationV1 struct {
	ConsultationID   uuid.UUID
	ClinicianID      string
	ClinicalNotes    string
	DiagnosisSummary string
	RecordedAt       time.Time
}

// EraseConsultationDataV1 erases sensitive data from a single Consultation aggregate.
type EraseConsultationDataV1 struct {
	ConsultationID uuid.UUID
	Reason         string
	ErasedAt       time.Time
}

// DestroyPatientKeyV1 permanently destroys a patient's DEK and writes a tombstone in consultation.
type DestroyPatientKeyV1 struct {
	PatientID uuid.UUID
}
