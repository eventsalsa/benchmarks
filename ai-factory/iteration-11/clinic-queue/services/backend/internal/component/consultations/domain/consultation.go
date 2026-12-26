package domain

import (
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// ConsultationStatus represents the lifecycle state of a consultation.
type ConsultationStatus string

const (
	ConsultationStatusNone       ConsultationStatus = ""
	ConsultationStatusPrepared   ConsultationStatus = "prepared"
	ConsultationStatusInProgress ConsultationStatus = "in_progress"
	ConsultationStatusCompleted  ConsultationStatus = "completed"
)

// ConsultationState holds the event-sourced state of a clinical consultation.
type ConsultationState struct {
	ConsultationID    uuid.UUID
	EntryID           uuid.UUID
	PatientID         uuid.UUID
	Room              string
	Status            ConsultationStatus
	ClinicianID       string
	Notes             string
	Outcome           string
	PatientDataErased bool
	PreparedAt        time.Time
	StartedAt         time.Time
	CompletedAt       time.Time
	ErasedAt          time.Time
}

// InitialConsultation constructs the empty initial state for a consultation stream.
func InitialConsultation(id string) ConsultationState {
	parsed, _ := uuid.Parse(id)
	return ConsultationState{ConsultationID: parsed}
}

// EvolveConsultation applies a consultation domain event to ConsultationState.
func EvolveConsultation(s ConsultationState, ev any) ConsultationState {
	switch e := ev.(type) {
	case eventsv1.ConsultationPrepared:
		s.ConsultationID = e.ConsultationID
		s.EntryID = e.EntryID
		s.PatientID = e.PatientID
		s.Room = e.Room
		s.Status = ConsultationStatusPrepared
		s.PreparedAt = e.PreparedAt
	case eventsv1.ConsultationStarted:
		s.Status = ConsultationStatusInProgress
		s.ClinicianID = e.ClinicianID
		s.StartedAt = e.StartedAt
	case eventsv1.ConsultationNotesRecorded:
		s.Notes = e.Notes
		if e.Outcome != "" {
			s.Outcome = e.Outcome
		}
	case eventsv1.ConsultationCompleted:
		s.Status = ConsultationStatusCompleted
		s.Outcome = e.Outcome
		s.CompletedAt = e.CompletedAt
	case eventsv1.ConsultationPatientDataErased:
		s.PatientDataErased = true
		s.Notes = ""
		s.ErasedAt = e.ErasedAt
	}
	return s
}
