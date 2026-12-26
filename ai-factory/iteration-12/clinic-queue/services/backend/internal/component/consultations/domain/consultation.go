package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// ConsultationStreamType is the event-store stream type for Consultation aggregates.
const ConsultationStreamType = "Consultation"

// Consultation status values.
const (
	ConsultationStatusInProgress = "in_progress"
	ConsultationStatusCompleted  = "completed"
)

// Consultation is the event-sourced state for a clinician consultation.
type Consultation struct {
	ID            uuid.UUID
	Exists        bool
	TicketID      uuid.UUID
	PatientID     uuid.UUID
	ClinicianID   uuid.UUID
	Status        string
	Notes         string
	OutcomeCode   string
	Summary       string
	PatientErased bool
	StartedAt     time.Time
	CompletedAt   time.Time
	ErasedAt      time.Time
}

// InitialConsultation returns the initial state for a Consultation stream.
func InitialConsultation(id string) Consultation {
	parsed, _ := uuid.Parse(id)
	return Consultation{ID: parsed}
}

// EvolveConsultation applies a consultations domain event to Consultation state.
func EvolveConsultation(state Consultation, event any) Consultation {
	switch ev := event.(type) {
	case eventsv1.ConsultationStarted:
		state.ID = ev.ConsultationID
		state.Exists = true
		state.TicketID = ev.TicketID
		state.PatientID = ev.PatientID
		state.ClinicianID = ev.ClinicianID
		state.Status = ConsultationStatusInProgress
		state.StartedAt = ev.StartedAt
	case eventsv1.ConsultationNotesRecorded:
		state.Notes = ev.Notes
	case eventsv1.ConsultationOutcomeRecorded:
		state.OutcomeCode = ev.OutcomeCode
		state.Summary = ev.Summary
	case eventsv1.ConsultationCompleted:
		state.Status = ConsultationStatusCompleted
		state.CompletedAt = ev.CompletedAt
	case eventsv1.ConsultationPatientDataErased:
		state.Notes = ""
		state.Summary = ""
		state.PatientErased = true
		state.ErasedAt = ev.ErasedAt
	}
	return state
}

// StartConsultation command payload.
type StartConsultation struct {
	ConsultationID uuid.UUID
	TicketID       uuid.UUID
	PatientID      uuid.UUID
	ClinicianID    uuid.UUID
	StartedAt      time.Time
	// Verified inside the write transaction before calling DecideStartConsultation.
	TicketCalled  bool
	TicketStarted bool
	PatientErased bool
}

// DecideStartConsultation validates invariants and emits ConsultationStarted.
func DecideStartConsultation(state Consultation, cmd StartConsultation) ([]any, error) {
	if cmd.ConsultationID == uuid.Nil() || cmd.TicketID == uuid.Nil() || cmd.PatientID == uuid.Nil() || cmd.ClinicianID == uuid.Nil() {
		return nil, ErrInvalidConsultationDetails
	}
	if state.Exists || cmd.TicketStarted {
		return nil, ErrConsultationAlreadyStarted
	}
	if cmd.PatientErased {
		return nil, ErrPatientErased
	}
	if !cmd.TicketCalled {
		return nil, ErrTicketNotCalled
	}
	return []any{
		eventsv1.ConsultationStarted{
			ConsultationID: cmd.ConsultationID,
			TicketID:       cmd.TicketID,
			PatientID:      cmd.PatientID,
			ClinicianID:    cmd.ClinicianID,
			StartedAt:      cmd.StartedAt.UTC(),
		},
	}, nil
}

// RecordConsultationNotes command payload.
type RecordConsultationNotes struct {
	ConsultationID uuid.UUID
	Notes          string
	RecordedAt     time.Time
	PatientErased  bool
}

// DecideRecordConsultationNotes validates invariants and emits ConsultationNotesRecorded.
func DecideRecordConsultationNotes(state Consultation, cmd RecordConsultationNotes) ([]any, error) {
	if !state.Exists {
		return nil, ErrConsultationNotFound
	}
	if state.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotActive
	}
	if state.PatientErased || cmd.PatientErased {
		return nil, ErrPatientErased
	}
	notes := strings.TrimSpace(cmd.Notes)
	if notes == "" {
		return nil, ErrEmptyNotes
	}
	return []any{
		eventsv1.ConsultationNotesRecorded{
			ConsultationID: state.ID,
			PatientID:      state.PatientID,
			Notes:          notes,
			RecordedAt:     cmd.RecordedAt.UTC(),
		},
	}, nil
}

// RecordConsultationOutcome command payload.
type RecordConsultationOutcome struct {
	ConsultationID uuid.UUID
	OutcomeCode    string
	Summary        string
	RecordedAt     time.Time
	PatientErased  bool
}

// DecideRecordConsultationOutcome validates invariants and emits ConsultationOutcomeRecorded.
func DecideRecordConsultationOutcome(state Consultation, cmd RecordConsultationOutcome) ([]any, error) {
	if !state.Exists {
		return nil, ErrConsultationNotFound
	}
	if state.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotActive
	}
	if state.PatientErased || cmd.PatientErased {
		return nil, ErrPatientErased
	}
	code := strings.TrimSpace(cmd.OutcomeCode)
	summary := strings.TrimSpace(cmd.Summary)
	if code == "" || summary == "" {
		return nil, ErrInvalidOutcome
	}
	return []any{
		eventsv1.ConsultationOutcomeRecorded{
			ConsultationID: state.ID,
			PatientID:      state.PatientID,
			OutcomeCode:    code,
			Summary:        summary,
			RecordedAt:     cmd.RecordedAt.UTC(),
		},
	}, nil
}

// CompleteConsultation command payload.
type CompleteConsultation struct {
	ConsultationID uuid.UUID
	CompletedAt    time.Time
}

// DecideCompleteConsultation transitions an active consultation with a recorded outcome to completed.
func DecideCompleteConsultation(state Consultation, cmd CompleteConsultation) ([]any, error) {
	if !state.Exists {
		return nil, ErrConsultationNotFound
	}
	if state.Status != ConsultationStatusInProgress {
		return nil, ErrConsultationNotActive
	}
	if state.OutcomeCode == "" {
		return nil, ErrOutcomeNotRecorded
	}
	return []any{
		eventsv1.ConsultationCompleted{
			ConsultationID: state.ID,
			PatientID:      state.PatientID,
			CompletedAt:    cmd.CompletedAt.UTC(),
		},
	}, nil
}

// EraseConsultationPatientData command payload.
type EraseConsultationPatientData struct {
	ConsultationID uuid.UUID
	ErasedAt       time.Time
}

// DecideEraseConsultationPatientData scrubs personal clinical fields. Already-erased is an idempotent no-op.
func DecideEraseConsultationPatientData(state Consultation, cmd EraseConsultationPatientData) ([]any, error) {
	if !state.Exists {
		return nil, ErrConsultationNotFound
	}
	if state.PatientErased {
		return nil, nil
	}
	return []any{
		eventsv1.ConsultationPatientDataErased{
			ConsultationID: state.ID,
			PatientID:      state.PatientID,
			ErasedAt:       cmd.ErasedAt.UTC(),
		},
	}, nil
}
