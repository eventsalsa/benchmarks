package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/domain/events/v1"
)

type CheckInPatient struct {
	TicketID     string
	PatientID    string
	PatientName  string
	ContactPhone string
	Complaint    string
	CheckedInAt  time.Time
}

func DecideCheckInPatient(state TriageTicket, cmd CheckInPatient) ([]any, error) {
	ticketID := strings.TrimSpace(cmd.TicketID)
	patientID := strings.TrimSpace(cmd.PatientID)
	patientName := strings.TrimSpace(cmd.PatientName)
	contactPhone := strings.TrimSpace(cmd.ContactPhone)
	complaint := strings.TrimSpace(cmd.Complaint)

	if ticketID == "" || patientID == "" || patientName == "" || contactPhone == "" || complaint == "" || cmd.CheckedInAt.IsZero() {
		return nil, ErrInvalidCheckIn
	}
	if state.ContactErased {
		return nil, ErrPatientContactErased
	}

	switch state.Status {
	case StatusNone:
		return []any{eventsv1.PatientCheckedIn{
			TicketID:     ticketID,
			PatientID:    patientID,
			PatientName:  patientName,
			ContactPhone: contactPhone,
			Complaint:    complaint,
			CheckedInAt:  cmd.CheckedInAt,
		}}, nil
	case StatusCheckedIn, StatusTriaged:
		if state.PatientID == patientID &&
			state.PatientName == patientName &&
			state.ContactPhone == contactPhone &&
			state.Complaint == complaint {
			return nil, nil
		}
		return nil, ErrTicketAlreadyExists
	default:
		return nil, ErrTicketAlreadyExists
	}
}
