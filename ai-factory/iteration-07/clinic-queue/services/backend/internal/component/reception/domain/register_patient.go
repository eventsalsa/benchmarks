package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

type RegisterPatient struct {
	PatientID    string
	FullName     string
	ContactPhone string
	RegisteredAt string
}

func DecideRegisterPatient(state Patient, cmd RegisterPatient) ([]v1.Event, error) {
	patientID := strings.TrimSpace(cmd.PatientID)
	fullName := strings.TrimSpace(cmd.FullName)
	contactPhone := strings.TrimSpace(cmd.ContactPhone)
	if state.Erased {
		return nil, ErrPatientErased
	}
	if patientID == "" || fullName == "" {
		return nil, ErrInvalidPatientDetails
	}
	if state.Registered {
		if state.FullName == fullName && state.ContactPhone == contactPhone {
			return nil, nil
		}
		return nil, ErrPatientAlreadyRegistered
	}
	return []v1.Event{
		v1.PatientRegistered{
			PatientID:    patientID,
			FullName:     fullName,
			ContactPhone: contactPhone,
			RegisteredAt: cmd.RegisteredAt,
		},
	}, nil
}
