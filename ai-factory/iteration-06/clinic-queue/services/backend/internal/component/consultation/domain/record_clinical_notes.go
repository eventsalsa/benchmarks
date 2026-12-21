package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

// RecordClinicalNotes records encrypted clinical notes for an opened consultation.
type RecordClinicalNotes struct {
	ConsultationID string
	Notes          string
	RecordedAt     time.Time
}

// DecideRecordClinicalNotes validates notes against the opened consultation state.
func DecideRecordClinicalNotes(state Consultation, cmd RecordClinicalNotes) ([]any, error) {
	if state.Status == "" {
		return nil, ErrConsultationNotFound
	}
	notes := strings.TrimSpace(cmd.Notes)
	if notes == "" {
		return nil, ErrMissingClinicalNotes
	}
	return []any{eventsv1.ClinicalNotesRecorded{
		ConsultationID: state.ConsultationID,
		PatientID:      state.PatientID,
		Notes:          notes,
		RecordedAt:     cmd.RecordedAt,
	}}, nil
}
