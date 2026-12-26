package domain

import (
	"net/mail"
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// RegisterPatientCmd represents the intent to register a new patient.
type RegisterPatientCmd struct {
	PatientID    uuid.UUID
	FullName     string
	Email        string
	Phone        string
	DateOfBirth  string
	RegisteredAt time.Time
}

// CanonicalizeEmail normalizes email for blind-index hashing and validation.
func CanonicalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// DecideRegisterPatient validates and emits PatientRegistered.
func DecideRegisterPatient(s PatientState, cmd RegisterPatientCmd) ([]any, error) {
	if s.Erased {
		return nil, ErrPatientDataErased
	}
	if s.Registered {
		return nil, nil
	}
	fullName := strings.TrimSpace(cmd.FullName)
	email := CanonicalizeEmail(cmd.Email)
	phone := strings.TrimSpace(cmd.Phone)
	dob := strings.TrimSpace(cmd.DateOfBirth)

	if cmd.PatientID == uuid.Nil() || fullName == "" || email == "" || phone == "" || dob == "" {
		return nil, ErrInvalidPatientDetails
	}
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, ErrInvalidPatientDetails
	}
	if _, err := time.Parse("2006-01-02", dob); err != nil {
		return nil, ErrInvalidPatientDetails
	}

	return []any{
		eventsv1.PatientRegistered{
			PatientID:    cmd.PatientID,
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			DateOfBirth:  dob,
			RegisteredAt: cmd.RegisteredAt.UTC(),
		},
	}, nil
}
