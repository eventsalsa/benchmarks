package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
)

const (
	// StatusOpened marks an opened consultation without clinical notes.
	StatusOpened = "opened"

	// StatusNotesRecorded marks a consultation with recorded clinical notes.
	StatusNotesRecorded = "notes_recorded"
)

// Consultation is the aggregate state for a single consultation.
type Consultation struct {
	ConsultationID  string
	VisitID         string
	PatientID       string
	ClinicID        string
	Room            string
	Status          string
	Notes           string
	OpenedAt        time.Time
	NotesRecordedAt time.Time
}

// InitialConsultation returns the empty state for a new consultation stream.
func InitialConsultation(id string) Consultation {
	return Consultation{ConsultationID: id}
}

// EvolveConsultation folds a consultation domain event into the aggregate state.
func EvolveConsultation(state Consultation, event any) Consultation {
	switch ev := event.(type) {
	case eventsv1.ConsultationOpened:
		state.ConsultationID = ev.ConsultationID
		state.VisitID = ev.VisitID
		state.PatientID = ev.PatientID
		state.ClinicID = ev.ClinicID
		state.Room = ev.Room
		state.Status = StatusOpened
		state.OpenedAt = ev.OpenedAt
	case eventsv1.ClinicalNotesRecorded:
		state.ConsultationID = ev.ConsultationID
		state.PatientID = ev.PatientID
		state.Notes = ev.Notes
		state.Status = StatusNotesRecorded
		state.NotesRecordedAt = ev.RecordedAt
	}
	return state
}
