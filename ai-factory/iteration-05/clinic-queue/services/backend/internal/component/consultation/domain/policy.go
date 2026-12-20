package domain

import (
	"strings"
	"time"
)

type PatientTriagedNotice struct {
	TicketID   string
	PatientID  string
	Priority   string
	AssessedAt time.Time
}

func HandlePatientTriagedNotice(notice PatientTriagedNotice) (StartConsultation, error) {
	ticketID := strings.TrimSpace(notice.TicketID)
	cmd := StartConsultation{
		ConsultationID: ticketID,
		TicketID:       ticketID,
		PatientID:      strings.TrimSpace(notice.PatientID),
		Priority:       notice.Priority,
		StartedAt:      notice.AssessedAt,
	}
	return validateStartCommand(cmd)
}
