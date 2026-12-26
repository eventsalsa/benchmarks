package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// RecordConsultationNotesCmd represents recording encrypted clinical notes and optional outcome.
type RecordConsultationNotesCmd struct {
	ConsultationID uuid.UUID
	Notes          string
	Outcome        string
	RecordedAt     time.Time
}

// DecideRecordConsultationNotes validates and emits ConsultationNotesRecorded.
func DecideRecordConsultationNotes(s ConsultationState, cmd RecordConsultationNotesCmd) ([]any, error) {
	if s.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if s.PatientDataErased {
		return nil, ErrPatientDataErased
	}
	if s.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotInProgress
	}
	notes := strings.TrimSpace(cmd.Notes)
	if notes == "" {
		return nil, ErrInvalidConsultationInput
	}
	return []any{
		eventsv1.ConsultationNotesRecorded{
			ConsultationID: s.ConsultationID,
			PatientID:      s.PatientID,
			Notes:          notes,
			Outcome:        strings.TrimSpace(cmd.Outcome),
			RecordedAt:     cmd.RecordedAt.UTC(),
		},
	}, nil
}
