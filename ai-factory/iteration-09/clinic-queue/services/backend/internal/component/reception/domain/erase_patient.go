package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type ErasePatient struct {
	PatientID string
	ErasedAt  time.Time
}

func DecideErasePatient(state PatientState, cmd ErasePatient) ([]any, error) {
	if state.Status == PatientStatusInitial {
		return nil, ErrPatientNotFound
	}
	if state.Status == PatientStatusErased {
		return nil, nil
	}
	if cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidEraseTimestamp
	}
	return []any{eventsv1.PatientErased{
		PatientID: state.PatientID,
		ErasedAt:  cmd.ErasedAt,
	}}, nil
}
