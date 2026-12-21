package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type OpenConsultation struct {
	ConsultationID string
	EntryID        string
	PatientID      string
	Room           string
	OpenedAt       string
}

func DecideOpenConsultation(state Consultation, cmd OpenConsultation) ([]v1.Event, error) {
	if state.Opened {
		return nil, nil
	}
	consultationID := strings.TrimSpace(cmd.ConsultationID)
	entryID := strings.TrimSpace(cmd.EntryID)
	patientID := strings.TrimSpace(cmd.PatientID)
	room := strings.TrimSpace(cmd.Room)
	if consultationID == "" || entryID == "" || patientID == "" || room == "" {
		return nil, ErrInvalidConsultationRequest
	}
	return []v1.Event{
		v1.ConsultationOpened{
			ConsultationID: consultationID,
			EntryID:        entryID,
			PatientID:      patientID,
			Room:           room,
			OpenedAt:       cmd.OpenedAt,
		},
	}, nil
}
