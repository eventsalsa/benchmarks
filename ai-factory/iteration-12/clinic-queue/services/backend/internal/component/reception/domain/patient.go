package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// PatientStreamType is the event-store stream type for Patient aggregates.
const PatientStreamType = "Patient"

// Patient is the event-sourced state for a clinic patient.
type Patient struct {
	ID           uuid.UUID
	Exists       bool
	FullName     string
	Email        *string
	Phone        *string
	Erased       bool
	RegisteredAt time.Time
	ErasedAt     time.Time
}

// InitialPatient returns the initial state for a Patient aggregate stream.
func InitialPatient(id string) Patient {
	parsed, _ := uuid.Parse(id)
	return Patient{ID: parsed}
}

// EvolvePatient applies a reception domain event to Patient state.
func EvolvePatient(state Patient, event any) Patient {
	switch ev := event.(type) {
	case eventsv1.PatientRegistered:
		state.ID = ev.PatientID
		state.Exists = true
		state.FullName = ev.FullName
		state.Email = cloneStringPtr(ev.Email)
		state.Phone = cloneStringPtr(ev.Phone)
		state.RegisteredAt = ev.RegisteredAt
	case eventsv1.PatientPersonalDataErased:
		state.ID = ev.PatientID
		state.FullName = ""
		state.Email = nil
		state.Phone = nil
		state.Erased = true
		state.ErasedAt = ev.ErasedAt
	}
	return state
}

// RegisterPatient command payload for Patient creation.
type RegisterPatient struct {
	PatientID    uuid.UUID
	FullName     string
	Email        *string
	Phone        *string
	RegisteredAt time.Time
	// Set by the transactional handler before calling DecideRegisterPatient.
	EmailTaken    bool
	IDAlreadyUsed bool
}

// DecideRegisterPatient validates and emits PatientRegistered.
func DecideRegisterPatient(state Patient, cmd RegisterPatient) ([]any, error) {
	if state.Erased || cmd.IDAlreadyUsed {
		return nil, ErrPatientAlreadyErased
	}
	if state.Exists {
		return nil, ErrInvalidPatientDetails
	}
	if cmd.PatientID == uuid.Nil() {
		return nil, ErrInvalidPatientDetails
	}
	fullName := strings.TrimSpace(cmd.FullName)
	if fullName == "" {
		return nil, ErrInvalidPatientDetails
	}
	if cmd.EmailTaken {
		return nil, ErrDuplicateEmail
	}
	email := normalizeOptional(cmd.Email)
	phone := normalizeOptional(cmd.Phone)
	return []any{
		eventsv1.PatientRegistered{
			PatientID:    cmd.PatientID,
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			RegisteredAt: cmd.RegisteredAt.UTC(),
		},
	}, nil
}

// ErasePatientPersonalData command payload for GDPR crypto-shredding.
type ErasePatientPersonalData struct {
	PatientID uuid.UUID
	ErasedAt  time.Time
}

// DecideErasePatientPersonalData validates and emits PatientPersonalDataErased.
// Repeating erasure on an already-erased patient is an idempotent no-op.
func DecideErasePatientPersonalData(state Patient, cmd ErasePatientPersonalData) ([]any, error) {
	if !state.Exists {
		return nil, ErrPatientNotFound
	}
	if state.Erased {
		return nil, nil
	}
	return []any{
		eventsv1.PatientPersonalDataErased{
			PatientID: state.ID,
			ErasedAt:  cmd.ErasedAt.UTC(),
		},
	}, nil
}

func cloneStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func normalizeOptional(p *string) *string {
	if p == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*p)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
