package cqrs

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

// NewListReservationsHandler lists reservations for a copy in a read-only transaction.
func NewListReservationsHandler(pool *pgxpool.Pool) query.Handler[queries.ListReservations, queries.ListReservationsResult] {
	return query.Func[queries.ListReservations, queries.ListReservationsResult](
		func(ctx context.Context, q queries.ListReservations) (queries.ListReservationsResult, error) {
			if _, err := uuid.Parse(q.CopyID); err != nil {
				return queries.ListReservationsResult{}, public.ErrCopyNotFound
			}
			reservations := make([]queries.ReservationEntry, 0)
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, `
					SELECT `+reservationEntryColumns+`
					FROM reservations
					WHERE copy_id = $1::uuid
					ORDER BY queue_position, reservation_id`, q.CopyID)
				if err != nil {
					return fmt.Errorf("list reservations for copy %s: %w", q.CopyID, err)
				}
				defer rows.Close()
				for rows.Next() {
					entry, scanErr := scanReservationEntry(rows)
					if scanErr != nil {
						return fmt.Errorf("scan reservation: %w", scanErr)
					}
					reservations = append(reservations, entry)
				}
				if err := rows.Err(); err != nil {
					return fmt.Errorf("iterate reservations: %w", err)
				}
				return nil
			})
			if err != nil {
				return queries.ListReservationsResult{}, err
			}
			return queries.ListReservationsResult{Reservations: reservations}, nil
		},
	)
}
