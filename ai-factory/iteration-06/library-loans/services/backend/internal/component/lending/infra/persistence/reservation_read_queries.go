package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type ReservationReadQueries struct {
	pool *pgxpool.Pool
}

func NewReservationReadQueries(pool *pgxpool.Pool) *ReservationReadQueries {
	return &ReservationReadQueries{pool: pool}
}

func (q *ReservationReadQueries) ListReservations(ctx context.Context) (*queries.ReservationList, error) {
	list := &queries.ReservationList{}
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(
			ctx,
			`SELECT reservation_id, copy_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at
			 FROM lending.reservations_view ORDER BY copy_id, queue_position, reservation_id`,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			view, scanErr := scanReservation(rows)
			if scanErr != nil {
				return scanErr
			}
			list.Reservations = append(list.Reservations, view)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (q *ReservationReadQueries) GetReservation(ctx context.Context, reservationID string) (*queries.ReservationView, error) {
	var view *queries.ReservationView
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(
			ctx,
			`SELECT reservation_id, copy_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at
			 FROM lending.reservations_view WHERE reservation_id = $1`,
			reservationID,
		)
		found, err := scanReservation(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrReservationNotFound
		}
		if err != nil {
			return err
		}
		view = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

func scanReservation(row rowScanner) (*queries.ReservationView, error) {
	var reservationID, copyID, patronID, status string
	var queuePosition int64
	var reservedAt, readyAt, cancelledAt pgtype.Timestamptz
	if err := row.Scan(
		&reservationID, &copyID, &patronID, &status, &queuePosition,
		&reservedAt, &readyAt, &cancelledAt,
	); err != nil {
		return nil, err
	}
	return &queries.ReservationView{
		ReservationId: reservationID,
		CopyId:        copyID,
		PatronId:      patronID,
		Status:        status,
		QueuePosition: queuePosition,
		ReservedAt:    formatProjectionTime(reservedAt),
		ReadyAt:       formatProjectionTime(readyAt),
		CancelledAt:   formatProjectionTime(cancelledAt),
	}, nil
}
