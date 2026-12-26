package domain

import (
	"strings"
	"time"
	"uuid"

	v1 "github.com/clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// ConsultationStatus enumerates lifecycle states of a Consultation.
type ConsultationStatus string

const (
	ConsultationStatusNone     ConsultationStatus = ""
	ConsultationStatusOpen     ConsultationStatus = "open"
	ConsultationStatusRecorded ConsultationStatus = "recorded"
	ConsultationStatusErased   ConsultationStatus = "erased"
)

// ConsultationState represents the current state of a Consultation aggregate.
type ConsultationState struct {
	ConsultationID   uuid.UUID
	EntryID          uuid.UUID
	PatientID        uuid.UUID
	Room             string
	TriageReason     string
	ClinicianID      string
	ClinicalNotes    string
	DiagnosisSummary string
	Status           ConsultationStatus
	OpenedAt         time.Time
	RecordedAt       time.Time
	ErasedAt         time.Time
}

// OpenConsultationCommand opens a consultation case from a called queue entry.
type OpenConsultationCommand struct {
	ConsultationID uuid.UUID
	EntryID        uuid.UUID
	PatientID      uuid.UUID
	Room           string
	TriageReason   string
	OpenedAt       time.Time
}

// RecordConsultationCommand records clinician notes and diagnosis.
type RecordConsultationCommand struct {
	ConsultationID   uuid.UUID
	ClinicianID      string
	ClinicalNotes    string
	DiagnosisSummary string
	RecordedAt       time.Time
}

// EraseConsultationDataCommand erases sensitive data from a consultation under GDPR.
type EraseConsultationDataCommand struct {
	ConsultationID uuid.UUID
	Reason         string
	ErasedAt       time.Time
}

// ConsultationInitial returns an empty ConsultationState.
func ConsultationInitial(_ string) ConsultationState {
	return ConsultationState{}
}

// ConsultationEvolve applies a domain event to ConsultationState.
func ConsultationEvolve(state ConsultationState, event any) ConsultationState {
	switch e := event.(type) {
	case v1.ConsultationOpened:
		state.ConsultationID = e.ConsultationID
		state.EntryID = e.EntryID
		state.PatientID = e.PatientID
		state.Room = e.Room
		state.TriageReason = e.TriageReason
		state.Status = ConsultationStatusOpen
		state.OpenedAt = e.OpenedAt
	case v1.ConsultationRecorded:
		state.ClinicianID = e.ClinicianID
		state.ClinicalNotes = e.ClinicalNotes
		state.DiagnosisSummary = e.DiagnosisSummary
		state.Status = ConsultationStatusRecorded
		state.RecordedAt = e.RecordedAt
	case v1.ConsultationDataErased:
		state.TriageReason = ""
		state.ClinicalNotes = ""
		state.DiagnosisSummary = ""
		state.Status = ConsultationStatusErased
		state.ErasedAt = e.ErasedAt
	}
	return state
}

// DecideOpenConsultation validates and emits ConsultationOpened (idempotent if already opened for same entry).
func DecideOpenConsultation(state ConsultationState, cmd OpenConsultationCommand) ([]any, error) {
	if cmd.ConsultationID == uuid.Nil() || cmd.EntryID == uuid.Nil() || cmd.PatientID == uuid.Nil() || strings.TrimSpace(cmd.Room) == "" {
		return nil, ErrInvalidConsultation
	}
	if state.Status == ConsultationStatusErased {
		return nil, ErrPatientErased
	}
	if state.Status != ConsultationStatusNone {
		if state.EntryID == cmd.EntryID {
			return nil, nil
		}
		return nil, ErrConsultationExists
	}
	return []any{v1.ConsultationOpened{
		ConsultationID: cmd.ConsultationID,
		EntryID:        cmd.EntryID,
		PatientID:      cmd.PatientID,
		Room:           strings.TrimSpace(cmd.Room),
		TriageReason:   strings.TrimSpace(cmd.TriageReason),
		OpenedAt:       cmd.OpenedAt.UTC(),
	}}, nil
}

// DecideRecordConsultation validates and emits ConsultationRecorded.
func DecideRecordConsultation(state ConsultationState, cmd RecordConsultationCommand) ([]any, error) {
	if state.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if state.Status == ConsultationStatusErased {
		return nil, ErrPatientErased
	}
	if state.Status == ConsultationStatusRecorded {
		return nil, ErrAlreadyRecorded
	}
	clinicianID := strings.TrimSpace(cmd.ClinicianID)
	notes := strings.TrimSpace(cmd.ClinicalNotes)
	diagnosis := strings.TrimSpace(cmd.DiagnosisSummary)
	if clinicianID == "" || notes == "" || diagnosis == "" {
		return nil, ErrInvalidNotes
	}
	return []any{v1.ConsultationRecorded{
		ConsultationID:   state.ConsultationID,
		EntryID:          state.EntryID,
		PatientID:        state.PatientID,
		ClinicianID:      clinicianID,
		ClinicalNotes:    notes,
		DiagnosisSummary: diagnosis,
		RecordedAt:       cmd.RecordedAt.UTC(),
	}}, nil
}

// DecideEraseConsultationData validates and emits ConsultationDataErased (idempotent if already erased).
func DecideEraseConsultationData(state ConsultationState, cmd EraseConsultationDataCommand) ([]any, error) {
	if state.Status == ConsultationStatusNone {
		return nil, ErrConsultationNotFound
	}
	if state.Status == ConsultationStatusErased {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "gdpr_erasure_request"
	}
	return []any{v1.ConsultationDataErased{
		ConsultationID: state.ConsultationID,
		PatientID:      state.PatientID,
		Reason:         reason,
		ErasedAt:       cmd.ErasedAt.UTC(),
	}}, nil
}
