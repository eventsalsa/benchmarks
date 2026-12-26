package domain

import (
	"time"
	"uuid"
)

// PatientErasedNotice is the translated inbound notice for PatientErasedPolicy.
type PatientErasedNotice struct {
	PatientID       uuid.UUID
	ConsultationIDs []uuid.UUID
	ErasedAt        time.Time
}

// OnPatientErased maps an erased patient and their consultation IDs to EraseConsultationPatientDataCmd commands.
func OnPatientErased(n PatientErasedNotice) []EraseConsultationPatientDataCmd {
	if n.PatientID == uuid.Nil() || len(n.ConsultationIDs) == 0 {
		return nil
	}
	cmds := make([]EraseConsultationPatientDataCmd, 0, len(n.ConsultationIDs))
	for _, cid := range n.ConsultationIDs {
		if cid == uuid.Nil() {
			continue
		}
		cmds = append(cmds, EraseConsultationPatientDataCmd{
			ConsultationID: cid,
			ErasedAt:       n.ErasedAt.UTC(),
		})
	}
	return cmds
}
