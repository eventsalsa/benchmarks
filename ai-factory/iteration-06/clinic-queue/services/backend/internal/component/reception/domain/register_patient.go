package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// RegisterPatient registers a new patient at reception.
type RegisterPatient struct {
	PatientID    string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
}

// DecideRegisterPatient validates a registration command against the patient state.
func DecideRegisterPatient(state Patient, cmd RegisterPatient) ([]any, error) {
	if strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.FullName) == "" ||
		strings.TrimSpace(cmd.Email) == "" ||
		strings.TrimSpace(cmd.Phone) == "" {
		return nil, ErrMissingPatientDetails
	}
	if state.Registered && !state.Erased {
		return nil, ErrPatientAlreadyRegistered
	}
	return []any{eventsv1.PatientRegistered{
		PatientID:    cmd.PatientID,
		FullName:     cmd.FullName,
		Email:        cmd.Email,
		Phone:        cmd.Phone,
		RegisteredAt: cmd.RegisteredAt,
	}}, nil
}
