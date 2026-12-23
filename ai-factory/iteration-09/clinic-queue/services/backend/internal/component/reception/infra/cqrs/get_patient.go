package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/query"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publicerrors "clinicqueue.dev/backend/internal/component/reception/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
)

func NewGetPatientHandler(bundle *recpersistence.Bundle) query.Handler[publicqueries.GetPatient, publicqueries.PatientView] {
	return query.Func[publicqueries.GetPatient, publicqueries.PatientView](func(ctx context.Context, q publicqueries.GetPatient) (publicqueries.PatientView, error) {
		id := strings.TrimSpace(q.PatientID)
		events, _, err := bundle.Patients.Load(ctx, id)
		if err != nil {
			return publicqueries.PatientView{}, err
		}
		if len(events) == 0 {
			return publicqueries.PatientView{}, publicerrors.ErrPatientNotFound
		}
		state := domain.FoldPatientState(id, events)
		view := publicqueries.PatientView{
			PatientID:    state.PatientID,
			Status:       string(state.Status),
			FullName:     state.FullName,
			DateOfBirth:  state.DateOfBirth,
			Email:        state.Email,
			Phone:        state.Phone,
			RegisteredAt: state.RegisteredAt,
		}
		if state.Status == domain.PatientStatusErased {
			erasedAt := state.ErasedAt
			view.ErasedAt = &erasedAt
		}
		return view, nil
	})
}
