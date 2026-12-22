package domain

import (
	"time"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// ErasePatientRecords destroys a patient's consultation encryption key, snapshots, and live PII.
type ErasePatientRecords struct {
	PatientID string
	ErasedAt  time.Time
}

// DecideErasePatientRecords emits PatientRecordsErased once and no-ops on duplicates.
func DecideErasePatientRecords(state ConsultationState, cmd ErasePatientRecords) ([]v1.Event, error) {
	if state.Erased {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientRecordsErased{PatientID: cmd.PatientID, ErasedAt: cmd.ErasedAt},
	}, nil
}
