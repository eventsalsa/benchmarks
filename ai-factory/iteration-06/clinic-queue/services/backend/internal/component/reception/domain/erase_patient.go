package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// ErasePatient erases a registered patient's sensitive PII.
type ErasePatient struct {
	PatientID string
	ErasedAt  time.Time
}

// DecideErasePatient validates an erasure command against the patient state.
// An already erased patient is an idempotent no-op.
func DecideErasePatient(state Patient, cmd ErasePatient) ([]any, error) {
	if strings.TrimSpace(cmd.PatientID) == "" || !state.Registered {
		return nil, ErrPatientNotFound
	}
	if state.Erased {
		return nil, nil
	}
	return []any{eventsv1.PatientErased{
		PatientID: cmd.PatientID,
		ErasedAt:  cmd.ErasedAt,
	}}, nil
}
