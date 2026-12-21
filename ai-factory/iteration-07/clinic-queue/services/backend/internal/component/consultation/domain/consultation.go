package domain

import (
	"slices"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

type ConsultationStatus string

const (
	ConsultationStatusOpened    ConsultationStatus = "opened"
	ConsultationStatusStarted   ConsultationStatus = "started"
	ConsultationStatusCompleted ConsultationStatus = "completed"
	ConsultationStatusRedacted  ConsultationStatus = "redacted"
)

// Note is a clinical note recorded on a consultation.
type Note struct {
	NoteID     string
	NoteText   string
	RecordedAt string
}

// Consultation is the state of a consultation stream keyed by consultation_id.
type Consultation struct {
	ConsultationID string
	EntryID        string
	PatientID      string
	Room           string
	OpenedAt       string
	ClinicianID    string
	BillingRef     string
	StartedAt      string
	Notes          []Note
	Outcome        string
	CompletedAt    string
	ErasedAt       string
	Status         ConsultationStatus
	Opened         bool
	Started        bool
	Completed      bool
	Redacted       bool
}

func InitialConsultation(consultationID string) Consultation {
	return Consultation{ConsultationID: consultationID}
}

func EvolveConsultation(state Consultation, event v1.Event) Consultation {
	switch e := event.(type) {
	case v1.ConsultationOpened:
		state.Opened = true
		state.Status = ConsultationStatusOpened
		state.EntryID = e.EntryID
		state.PatientID = e.PatientID
		state.Room = e.Room
		state.OpenedAt = e.OpenedAt
	case v1.ConsultationStarted:
		state.Started = true
		if state.Status != ConsultationStatusCompleted {
			state.Status = ConsultationStatusStarted
		}
		state.ClinicianID = e.ClinicianID
		state.BillingRef = e.BillingRef
		state.StartedAt = e.StartedAt
	case v1.ClinicalNoteRecorded:
		if !slices.ContainsFunc(state.Notes, func(note Note) bool { return note.NoteID == e.NoteID }) {
			state.Notes = append(state.Notes, Note{NoteID: e.NoteID, NoteText: e.NoteText, RecordedAt: e.RecordedAt})
		}
	case v1.ConsultationCompleted:
		state.Completed = true
		state.Status = ConsultationStatusCompleted
		state.Outcome = e.Outcome
		state.CompletedAt = e.CompletedAt
	case v1.ConsultationPatientErased:
		state.Redacted = true
		state.Status = ConsultationStatusRedacted
		state.ErasedAt = e.ErasedAt
		state.Notes = nil
	}
	return state
}

func (c Consultation) HasNote(noteID string) bool {
	return slices.ContainsFunc(c.Notes, func(note Note) bool { return note.NoteID == noteID })
}
