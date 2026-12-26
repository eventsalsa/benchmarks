package domain

import (
	"time"
	"uuid"
)

// PatientCalledNotice is the local domain notice translated from reception.integration.patient_called.v1.
type PatientCalledNotice struct {
	TicketID  uuid.UUID
	PatientID uuid.UUID
	QueueDate string
	CalledAt  time.Time
}

// PatientCalledPolicy maps a called-ticket notice to RecordCalledTicket.
func PatientCalledPolicy(notice PatientCalledNotice) RecordCalledTicket {
	return RecordCalledTicket{
		TicketID:  notice.TicketID,
		PatientID: notice.PatientID,
		QueueDate: notice.QueueDate,
		CalledAt:  notice.CalledAt.UTC(),
	}
}

// PatientErasedNotice is the local domain notice translated from reception.integration.patient_erased.v1.
type PatientErasedNotice struct {
	PatientID uuid.UUID
	ErasedAt  time.Time
}

// PatientErasurePolicy maps a patient-erased notice and consultation IDs to EraseConsultationPatientData commands.
func PatientErasurePolicy(notice PatientErasedNotice, consultationIDs []uuid.UUID) []EraseConsultationPatientData {
	if len(consultationIDs) == 0 {
		return nil
	}
	cmds := make([]EraseConsultationPatientData, 0, len(consultationIDs))
	for _, cid := range consultationIDs {
		cmds = append(cmds, EraseConsultationPatientData{
			ConsultationID: cid,
			ErasedAt:       notice.ErasedAt.UTC(),
		})
	}
	return cmds
}
