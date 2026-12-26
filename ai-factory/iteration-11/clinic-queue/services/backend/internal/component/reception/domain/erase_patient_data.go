package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// ErasePatientDataCmd represents the GDPR erasure request for a patient.
type ErasePatientDataCmd struct {
	PatientID uuid.UUID
	Reason    string
	ErasedAt  time.Time
}

// DecideErasePatientData validates and emits PatientErased (idempotent on already-erased patient).
func DecideErasePatientData(s PatientState, cmd ErasePatientDataCmd) ([]any, error) {
	if !s.Registered {
		return nil, ErrPatientNotFound
	}
	if s.Erased {
		return nil, nil
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidPatientDetails
	}
	return []any{
		eventsv1.PatientErased{
			PatientID: s.ID,
			Reason:    reason,
			ErasedAt:  cmd.ErasedAt.UTC(),
		},
	}, nil
}
