package cqrs

import (
	"context"
	"strings"
	"time"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
)

func NewListQueueEntriesHandler(bundle *recpersistence.Bundle) query.Handler[publicqueries.ListQueueEntries, []publicqueries.QueueEntryView] {
	return query.Func[publicqueries.ListQueueEntries, []publicqueries.QueueEntryView](func(ctx context.Context, q publicqueries.ListQueueEntries) ([]publicqueries.QueueEntryView, error) {
		entries := make([]publicqueries.QueueEntryView, 0)
		err := cqrspostgres.InReadTx(ctx, bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT queue_entry_id, patient_id, location_id, ticket_number, status, priority,
					checked_in_at, called_at, cancelled_at, no_show_at
				FROM reception.queue_board
				WHERE ($1 = '' OR location_id = $1)
				  AND ($2 = '' OR status = $2)
				ORDER BY checked_in_at, ticket_number`,
				strings.TrimSpace(q.LocationID), strings.TrimSpace(q.Status))
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var (
					entry       publicqueries.QueueEntryView
					calledAt    pgtype.Timestamptz
					cancelledAt pgtype.Timestamptz
					noShowAt    pgtype.Timestamptz
				)
				if err := rows.Scan(
					&entry.QueueEntryID, &entry.PatientID, &entry.LocationID, &entry.TicketNumber,
					&entry.Status, &entry.Priority, &entry.CheckedInAt, &calledAt, &cancelledAt, &noShowAt,
				); err != nil {
					return err
				}
				entry.CalledAt = timestampPtr(calledAt)
				entry.CancelledAt = timestampPtr(cancelledAt)
				entry.NoShowAt = timestampPtr(noShowAt)
				entries = append(entries, entry)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, err
		}
		return entries, nil
	})
}

func timestampPtr(ts pgtype.Timestamptz) *time.Time {
	if !ts.Valid {
		return nil
	}
	value := ts.Time
	return &value
}
