package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/query"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
)

func NewGetConsultationPatientHandler(bundle *conspersistence.Bundle) query.Handler[publicqueries.GetConsultationPatient, publicqueries.ConsultationPatientView] {
	return query.Func[publicqueries.GetConsultationPatient, publicqueries.ConsultationPatientView](func(ctx context.Context, q publicqueries.GetConsultationPatient) (publicqueries.ConsultationPatientView, error) {
		id := strings.TrimSpace(q.PatientID)
		events, _, err := bundle.ConsultationPatient.Load(ctx, id)
		if err != nil {
			return publicqueries.ConsultationPatientView{}, err
		}
		if len(events) == 0 {
			return publicqueries.ConsultationPatientView{}, publicerrors.ErrConsultationPatientNotFound
		}
		state := domain.FoldConsultationPatientState(id, events)
		view := publicqueries.ConsultationPatientView{
			PatientID:   state.PatientID,
			Status:      string(state.Status),
			FullName:    state.FullName,
			DateOfBirth: state.DateOfBirth,
			Email:       state.Email,
			Phone:       state.Phone,
			SyncedAt:    state.SyncedAt,
		}
		if state.Status == domain.ConsultationPatientStatusErased {
			erasedAt := state.ErasedAt
			view.ErasedAt = &erasedAt
		}
		return view, nil
	})
}
