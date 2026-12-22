package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// RegisterPatient registers a patient and creates their erasable encryption key.
type RegisterPatient struct {
	PatientID    string
	FullName     string
	ContactInfo  string
	RegisteredAt time.Time
}

// DecideRegisterPatient emits PatientRegistered once for a new patient and no-ops for duplicates.
func DecideRegisterPatient(state PatientState, cmd RegisterPatient) ([]v1.Event, error) {
	if state.Erased {
		return nil, ErrPatientErased
	}
	if state.Registered {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientRegistered{
			PatientID:    cmd.PatientID,
			FullName:     cmd.FullName,
			ContactInfo:  cmd.ContactInfo,
			RegisteredAt: cmd.RegisteredAt,
		},
	}, nil
}
