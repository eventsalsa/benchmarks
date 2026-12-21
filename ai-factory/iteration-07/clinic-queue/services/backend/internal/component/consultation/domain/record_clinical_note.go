package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type RecordClinicalNote struct {
	ConsultationID string
	NoteID         string
	NoteText       string
	RecordedAt     string
}

func DecideRecordClinicalNote(state Consultation, cmd RecordClinicalNote) ([]v1.Event, error) {
	if !state.Opened {
		return nil, ErrUnknownConsultation
	}
	if state.Redacted {
		return nil, ErrPatientErased
	}
	noteID := strings.TrimSpace(cmd.NoteID)
	noteText := strings.TrimSpace(cmd.NoteText)
	if noteID == "" || noteText == "" {
		return nil, ErrInvalidClinicalNote
	}
	if state.HasNote(noteID) {
		return nil, nil
	}
	return []v1.Event{
		v1.ClinicalNoteRecorded{
			ConsultationID: state.ConsultationID,
			PatientID:      state.PatientID,
			NoteID:         noteID,
			NoteText:       noteText,
			RecordedAt:     cmd.RecordedAt,
		},
	}, nil
}
