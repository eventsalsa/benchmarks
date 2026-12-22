package domain

import (
	"time"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// RecordClinicalNote appends an encrypted clinical note to an active consultation.
type RecordClinicalNote struct {
	ConsultationID string
	PatientID      string
	NoteText       string
	RecordedAt     time.Time
}

// DecideRecordClinicalNote emits ClinicalNoteRecorded for an active consultation.
func DecideRecordClinicalNote(state ConsultationState, cmd RecordClinicalNote) ([]v1.Event, error) {
	if !state.Started {
		return nil, ErrConsultationNotFound
	}
	if state.Erased {
		return nil, ErrPatientErased
	}
	if state.Completed {
		return nil, ErrConsultationCompleted
	}
	if state.PatientID != cmd.PatientID {
		return nil, ErrConsultationPatientMismatch
	}
	return []v1.Event{
		v1.ClinicalNoteRecorded{
			ConsultationID: state.ConsultationID,
			PatientID:      state.PatientID,
			NoteText:       cmd.NoteText,
			RecordedAt:     cmd.RecordedAt,
		},
	}, nil
}
