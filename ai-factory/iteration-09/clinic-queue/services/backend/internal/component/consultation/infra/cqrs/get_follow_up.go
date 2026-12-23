package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"

	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publicerrors "clinicqueue.dev/backend/internal/component/consultation/public/errors"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
)

func NewGetFollowUpHandler(bundle *conspersistence.Bundle) query.Handler[publicqueries.GetFollowUp, publicqueries.FollowUpView] {
	return query.Func[publicqueries.GetFollowUp, publicqueries.FollowUpView](func(ctx context.Context, q publicqueries.GetFollowUp) (publicqueries.FollowUpView, error) {
		id := strings.TrimSpace(q.FollowUpID)
		var view publicqueries.FollowUpView
		err := cqrspostgres.InReadTx(ctx, bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
			err := tx.QueryRow(ctx, `
				SELECT f.follow_up_id, f.patient_id, f.clinician_id, f.scheduled_for, f.scheduled_at
				FROM consultation.follow_up_schedule f
				JOIN consultation.consultation_patient_directory d
					ON d.patient_id = f.patient_id AND d.status = 'registered'
				WHERE f.follow_up_id = $1`, id).Scan(
				&view.FollowUpID, &view.PatientID, &view.ClinicianID, &view.ScheduledFor, &view.ScheduledAt,
			)
			if errors.Is(err, pgx.ErrNoRows) {
				return publicerrors.ErrFollowUpNotFound
			}
			return err
		})
		if err != nil {
			return publicqueries.FollowUpView{}, err
		}
		return view, nil
	})
}
