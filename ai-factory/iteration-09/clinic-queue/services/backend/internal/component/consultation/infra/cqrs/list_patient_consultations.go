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

func NewListPatientConsultationsHandler(bundle *conspersistence.Bundle) query.Handler[publicqueries.ListPatientConsultations, []publicqueries.ConsultationSummaryView] {
	return query.Func[publicqueries.ListPatientConsultations, []publicqueries.ConsultationSummaryView](func(ctx context.Context, q publicqueries.ListPatientConsultations) ([]publicqueries.ConsultationSummaryView, error) {
		items := make([]publicqueries.ConsultationSummaryView, 0)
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
				SELECT consultation_id, patient_id, clinician_id, recorded_at
				FROM consultation.consultation_summaries
				WHERE patient_id = $1
				ORDER BY recorded_at, consultation_id`, patientID)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var item publicqueries.ConsultationSummaryView
				if err := rows.Scan(&item.ConsultationID, &item.PatientID, &item.ClinicianID, &item.RecordedAt); err != nil {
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
