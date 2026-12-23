package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
)

func NewGetConsultationHandler(bundle *conspersistence.Bundle) query.Handler[publicqueries.GetConsultation, publicqueries.ConsultationView] {
	return query.Func[publicqueries.GetConsultation, publicqueries.ConsultationView](func(ctx context.Context, q publicqueries.GetConsultation) (publicqueries.ConsultationView, error) {
		id := strings.TrimSpace(q.ConsultationID)
		var view publicqueries.ConsultationView
		err := cqrspostgres.InReadTx(ctx, bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
			events, _, err := bundle.Consultations.LoadTx(ctx, tx, id)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return publicerrors.ErrConsultationNotFound
			}
			state := domain.FoldConsultationState(id, events)
			status := "recorded"
			var directoryStatus string
			err = tx.QueryRow(ctx, `
				SELECT status FROM consultation.consultation_patient_directory
				WHERE patient_id = $1`, state.PatientID).Scan(&directoryStatus)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil && directoryStatus == "erased" {
				status = "erased"
			}
			view = publicqueries.ConsultationView{
				ConsultationID: state.ConsultationID,
				PatientID:      state.PatientID,
				ClinicianID:    state.ClinicianID,
				Notes:          state.Notes,
				Diagnosis:      state.Diagnosis,
				RecordedAt:     state.RecordedAt,
				Status:         status,
			}
			return nil
		})
		if err != nil {
			return publicqueries.ConsultationView{}, err
		}
		return view, nil
	})
}
