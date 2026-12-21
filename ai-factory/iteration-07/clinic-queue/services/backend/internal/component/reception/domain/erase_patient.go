package domain

import v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"

type ErasePatient struct {
	PatientID string
	ErasedAt  string
}

func DecideErasePatient(state Patient, cmd ErasePatient) ([]v1.Event, error) {
	if !state.Registered {
		return nil, ErrUnknownPatient
	}
	if state.Erased {
		return nil, nil
	}
	return []v1.Event{
		v1.PatientErased{
			PatientID: state.PatientID,
			ErasedAt:  cmd.ErasedAt,
		},
	}, nil
}
