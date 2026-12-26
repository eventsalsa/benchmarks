package domain

import (
	"time"
	"uuid"
)

// PatientCalledNotice is the translated inbound notice for PatientCalledPolicy.
type PatientCalledNotice struct {
	ConsultationID uuid.UUID
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	Room           string
	CalledAt       time.Time
}

// OnPatientCalled maps an inbound PatientCalled notice to PrepareConsultationCmd.
func OnPatientCalled(n PatientCalledNotice) []PrepareConsultationCmd {
	if n.EntryID == uuid.Nil() || n.PatientID == uuid.Nil() || n.Room == "" {
		return nil
	}
	return []PrepareConsultationCmd{{
		ConsultationID: n.ConsultationID,
		EntryID:        n.EntryID,
		PatientID:      n.PatientID,
		Room:           n.Room,
		PreparedAt:     n.CalledAt.UTC(),
	}}
}
