package domain

import (
	"net/mail"
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type RegisterPatient struct {
	PatientID    string
	FullName     string
	DateOfBirth  string
	Email        string
	Phone        string
	RegisteredAt time.Time
}

func DecideRegisterPatient(state PatientState, cmd RegisterPatient) ([]any, error) {
	if state.Status == PatientStatusRegistered || state.Status == PatientStatusErased {
		return nil, ErrPatientAlreadyExists
	}
	patientID := strings.TrimSpace(cmd.PatientID)
	fullName := strings.TrimSpace(cmd.FullName)
	email := strings.ToLower(strings.TrimSpace(cmd.Email))
	phone := strings.TrimSpace(cmd.Phone)
	dob := strings.TrimSpace(cmd.DateOfBirth)
	if patientID == "" || fullName == "" || email == "" || phone == "" {
		return nil, ErrInvalidPatientProfile
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return nil, ErrInvalidPatientProfile
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return nil, ErrInvalidPatientProfile
	}
	birth, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return nil, ErrInvalidPatientProfile
	}
	registeredDate := time.Date(cmd.RegisteredAt.Year(), cmd.RegisteredAt.Month(), cmd.RegisteredAt.Day(), 0, 0, 0, 0, time.UTC)
	if birth.After(registeredDate) {
		return nil, ErrInvalidPatientProfile
	}
	return []any{eventsv1.PatientRegistered{
		PatientID:    patientID,
		FullName:     fullName,
		DateOfBirth:  dob,
		Email:        email,
		Phone:        phone,
		RegisteredAt: cmd.RegisteredAt,
	}}, nil
}
