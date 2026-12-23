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

func NewListPatientFollowUpsHandler(bundle *conspersistence.Bundle) query.Handler[publicqueries.ListPatientFollowUps, []publicqueries.FollowUpView] {
	return query.Func[publicqueries.ListPatientFollowUps, []publicqueries.FollowUpView](func(ctx context.Context, q publicqueries.ListPatientFollowUps) ([]publicqueries.FollowUpView, error) {
		items := make([]publicqueries.FollowUpView, 0)
		err := cqrspostgres.InReadTx(ctx, bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
			patientID := strings.TrimSpace(q.PatientID)
			var status string
			err := tx.QueryRow(ctx, `
				SELECT status FROM consultation.consultation_patient_directory
				WHERE patient_id = $1`, patientID).Scan(&status)
			if errors.Is(err, pgx.ErrNoRows) {
				return publicerrors.ErrConsultationPatientNotFound
			}
			if err != nil {
				return err
			}
			if status != "registered" {
				return nil
			}
			rows, err := tx.Query(ctx, `
				SELECT follow_up_id, patient_id, clinician_id, scheduled_for, scheduled_at
				FROM consultation.follow_up_schedule
				WHERE patient_id = $1
				ORDER BY scheduled_for, follow_up_id`, patientID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var item publicqueries.FollowUpView
				if err := rows.Scan(&item.FollowUpID, &item.PatientID, &item.ClinicianID, &item.ScheduledFor, &item.ScheduledAt); err != nil {
					return err
				}
				items = append(items, item)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		return items, nil
	})
}
