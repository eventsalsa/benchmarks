package domain

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

type UpdatePatientContact struct {
	PatientID    string
	ContactPhone string
	UpdatedAt    string
}

func DecideUpdatePatientContact(state Patient, cmd UpdatePatientContact) ([]v1.Event, error) {
	if !state.Registered {
		return nil, ErrUnknownPatient
	}
	if state.Erased {
		return nil, ErrPatientErased
	}
	contactPhone := strings.TrimSpace(cmd.ContactPhone)
	if contactPhone == "" {
		return nil, ErrInvalidContactPhone
	}
	if contactPhone == state.ContactPhone {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientContactUpdated{
			PatientID:    state.PatientID,
			ContactPhone: contactPhone,
			UpdatedAt:    cmd.UpdatedAt,
		},
	}, nil
}
