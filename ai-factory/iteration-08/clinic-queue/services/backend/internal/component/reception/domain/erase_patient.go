package domain

import (
	"time"

	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// ErasePatient destroys a patient's erasable key, snapshots, and live PII.
type ErasePatient struct {
	PatientID string
	ErasedAt  time.Time
}

// DecideErasePatient emits PatientErased once and no-ops on repeated erasure.
func DecideErasePatient(state PatientState, cmd ErasePatient) ([]v1.Event, error) {
	if state.Erased {
		return nil, nil
	}
	if !state.Registered {
		return nil, ErrPatientNotFound
	}
	return []v1.Event{
		v1.PatientErased{PatientID: cmd.PatientID, ErasedAt: cmd.ErasedAt},
	}, nil
}
