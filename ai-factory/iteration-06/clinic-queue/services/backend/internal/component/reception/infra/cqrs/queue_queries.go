package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"clinicqueue/internal/component/reception/public"
	"clinicqueue/internal/component/reception/public/queries"
)

// QueueQueries serves the clinic queue board read query.
type QueueQueries struct {
	db cqrspostgres.TxBeginner
}

// NewQueueQueries constructs the reception queue query handler.
func NewQueueQueries(db cqrspostgres.TxBeginner) *QueueQueries {
	if db == nil {
		panic("reception cqrs: db is required")
	}
	return &QueueQueries{db: db}
}

// GetClinicQueue returns queue entries ordered by FIFO position.
func (h *QueueQueries) GetClinicQueue(
	ctx context.Context,
	q *queries.GetClinicQueue,
) (*queries.GetClinicQueueResponse, error) {
	clinicID, ok := canonicalUUID(q.GetClinicId())
	if !ok {
		return nil, public.ErrInvalidClinicID
	}
	resp := &queries.GetClinicQueueResponse{}
	err := cqrspostgres.InReadTx(ctx, h.db, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT clinic_id::text, visit_id::text, patient_id::text, status,
				COALESCE(room, ''), position, checked_in_at, called_at
			FROM reception.clinic_queue_entries
			WHERE clinic_id = $1::uuid
			ORDER BY position ASC, visit_id ASC
		`, clinicID)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var (
				clinicID    string
				visitID     string
				patientID   string
				status      string
				room        string
				position    int64
				checkedInAt pgTimestamp
				calledAt    pgTimestamp
			)
			if err := rows.Scan(
				&clinicID,
				&visitID,
				&patientID,
				&status,
				&room,
				&position,
				&checkedInAt,
				&calledAt,
			); err != nil {
				return err
			}
			entry := &queries.QueueEntry{
				ClinicId:    clinicID,
				VisitId:     visitID,
				PatientId:   patientID,
				Status:      status,
				Room:        room,
				Position:    position,
				CheckedInAt: timestampOrNil(checkedInAt.Time),
			}
			if calledAt.Valid {
				entry.CalledAt = timestampOrNil(calledAt.Time)
			}
			resp.Entries = append(resp.Entries, entry)
		}
		return rows.Err()
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "22P02" {
			return nil, public.ErrInvalidClinicID
		}
		return nil, MapError(err)
	}
	return resp, nil
}
