package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// UpdatePatientContact updates the contact channel of an existing patient.
type UpdatePatientContact struct {
	PatientID   string
	ContactInfo string
	UpdatedAt   time.Time
}

// DecideUpdatePatientContact emits PatientContactUpdated when the contact changes.
func DecideUpdatePatientContact(state PatientState, cmd UpdatePatientContact) ([]v1.Event, error) {
	if state.Erased {
		return nil, ErrPatientErased
	}
	if !state.Registered {
		return nil, ErrPatientNotFound
	}
	if state.ContactInfo == cmd.ContactInfo {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientContactUpdated{
			PatientID:   cmd.PatientID,
			ContactInfo: cmd.ContactInfo,
			UpdatedAt:   cmd.UpdatedAt,
		},
	}, nil
}
