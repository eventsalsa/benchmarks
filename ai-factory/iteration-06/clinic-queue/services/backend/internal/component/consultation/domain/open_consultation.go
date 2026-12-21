package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

// OpenConsultation opens a consultation for a called clinic visit.
type OpenConsultation struct {
	ConsultationID string
	VisitID        string
	PatientID      string
	ClinicID       string
	Room           string
	OpenedAt       time.Time
}

// DecideOpenConsultation opens a new consultation or no-ops when already opened.
func DecideOpenConsultation(state Consultation, cmd OpenConsultation) ([]any, error) {
	if state.Status != "" {
		return nil, nil
	}
	return []any{eventsv1.ConsultationOpened{
		ConsultationID: cmd.ConsultationID,
		VisitID:        cmd.VisitID,
		PatientID:      cmd.PatientID,
		ClinicID:       cmd.ClinicID,
		Room:           cmd.Room,
		OpenedAt:       cmd.OpenedAt,
	}}, nil
}
