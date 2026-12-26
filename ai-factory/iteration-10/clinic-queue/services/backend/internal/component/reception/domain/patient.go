package domain

import (
	"strings"
	"time"
	"uuid"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// PatientState represents the current state of a Patient aggregate.
type PatientState struct {
	PatientID    uuid.UUID
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	Registered   bool
	Erased       bool
	RegisteredAt time.Time
	ErasedAt     time.Time
}

// RegisterPatientCommand requests registering a new patient.
type RegisterPatientCommand struct {
	PatientID    uuid.UUID
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	RegisteredAt time.Time
}

// ErasePatientCommand requests GDPR erasure of a patient.
type ErasePatientCommand struct {
	PatientID uuid.UUID
	Reason    string
	ErasedAt  time.Time
}

// PatientInitial returns an empty initial PatientState.
func PatientInitial(_ string) PatientState {
	return PatientState{}
}

// PatientEvolve applies a domain event to PatientState.
func PatientEvolve(state PatientState, event any) PatientState {
	switch e := event.(type) {
	case v1.PatientRegistered:
		state.PatientID = e.PatientID
		state.FullName = e.FullName
		state.Email = e.Email
		state.Phone = e.Phone
		state.DateOfBirth = e.DateOfBirth
		state.Registered = true
		state.RegisteredAt = e.RegisteredAt
	case v1.PatientErased:
		state.FullName = ""
		state.Email = ""
		state.Phone = ""
		state.DateOfBirth = ""
		state.Erased = true
		state.ErasedAt = e.ErasedAt
	}
	return state
}

// CanonicalizeEmail normalizes email addresses for consistent blind-index hashing.
func CanonicalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isValidEmail(email string) bool {
	local, domain, ok := strings.Cut(email, "@")
	return ok && local != "" && domain != "" && !strings.Contains(domain, "@") && !strings.ContainsAny(email, " \t\n\r")
}

// DecideRegisterPatient validates and emits PatientRegistered.
func DecideRegisterPatient(state PatientState, cmd RegisterPatientCommand) ([]any, error) {
	if state.Erased {
		return nil, ErrPatientErased
	}
	if state.Registered {
		return nil, ErrPatientAlreadyExists
	}
	fullName := strings.TrimSpace(cmd.FullName)
	email := CanonicalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	dob := strings.TrimSpace(cmd.DateOfBirth)
	if cmd.PatientID == uuid.Nil() || fullName == "" || !isValidEmail(email) || phone == "" || dob == "" {
		return nil, ErrInvalidPatientDetails
	}
	return []any{v1.PatientRegistered{
		PatientID:    cmd.PatientID,
		FullName:     fullName,
		Email:        email,
		Phone:        phone,
		DateOfBirth:  dob,
		RegisteredAt: cmd.RegisteredAt.UTC(),
	}}, nil
}

// DecideErasePatient validates and emits PatientErased (idempotent if already erased).
func DecideErasePatient(state PatientState, cmd ErasePatientCommand) ([]any, error) {
	if !state.Registered {
		return nil, ErrPatientNotFound
	}
	if state.Erased {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "gdpr_erasure_request"
	}
	return []any{v1.PatientErased{
		PatientID: state.PatientID,
		Reason:    reason,
		ErasedAt:  cmd.ErasedAt.UTC(),
	}}, nil
}
