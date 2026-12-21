package projections

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type ReservationsViewStore struct {
	pool *pgxpool.Pool
}

func NewReservationsViewStore(pool *pgxpool.Pool) *ReservationsViewStore {
	return &ReservationsViewStore{pool: pool}
}

func (s *ReservationsViewStore) ApplyCopyReserved(
	ctx context.Context,
	event *publicevents.CopyReserved,
	aggregateVersion int64,
) error {
	reservedAt, err := parseEventTimestamp(event.GetReservedAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.reservations_view AS rv
		   (reservation_id, copy_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at, last_version)
		 VALUES ($1, $2, $3, 'waiting', $4, $5, NULL, NULL, $6)
		 ON CONFLICT (reservation_id) DO UPDATE SET
		   copy_id = EXCLUDED.copy_id,
		   patron_id = EXCLUDED.patron_id,
		   queue_position = CASE WHEN rv.queue_position = 0 THEN EXCLUDED.queue_position ELSE rv.queue_position END,
		   reserved_at = COALESCE(rv.reserved_at, EXCLUDED.reserved_at),
		   status = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN EXCLUDED.status ELSE rv.status END,
		   ready_at = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN NULL ELSE rv.ready_at END,
		   cancelled_at = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN NULL ELSE rv.cancelled_at END,
		   last_version = GREATEST(rv.last_version, EXCLUDED.last_version)`,
		event.GetReservationId(), event.GetCopyId(), event.GetPatronId(),
		event.GetQueuePosition(), reservedAt, aggregateVersion,
	)
	return err
}

func (s *ReservationsViewStore) ApplyReservationReady(
	ctx context.Context,
	event *publicevents.ReservationReady,
	aggregateVersion int64,
) error {
	readyAt, err := parseEventTimestamp(event.GetReadyAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.reservations_view AS rv
		   (reservation_id, copy_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at, last_version)
		 VALUES ($1, $2, $3, 'ready', 0, NULL, $4, NULL, $5)
		 ON CONFLICT (reservation_id) DO UPDATE SET
		   copy_id = EXCLUDED.copy_id,
		   patron_id = EXCLUDED.patron_id,
		   status = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN EXCLUDED.status ELSE rv.status END,
		   ready_at = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN EXCLUDED.ready_at ELSE COALESCE(rv.ready_at, EXCLUDED.ready_at) END,
		   cancelled_at = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN NULL ELSE rv.cancelled_at END,
		   last_version = GREATEST(rv.last_version, EXCLUDED.last_version)`,
		event.GetReservationId(), event.GetCopyId(), event.GetPatronId(),
		readyAt, aggregateVersion,
	)
	return err
}

func (s *ReservationsViewStore) ApplyReservationCancelled(
	ctx context.Context,
	event *publicevents.ReservationCancelled,
	aggregateVersion int64,
) error {
	cancelledAt, err := parseEventTimestamp(event.GetCancelledAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.reservations_view AS rv
		   (reservation_id, copy_id, patron_id, status, queue_position, reserved_at, ready_at, cancelled_at, last_version)
		 VALUES ($1, $2, $3, 'cancelled', 0, NULL, NULL, $4, $5)
		 ON CONFLICT (reservation_id) DO UPDATE SET
		   copy_id = EXCLUDED.copy_id,
		   patron_id = EXCLUDED.patron_id,
		   status = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN EXCLUDED.status ELSE rv.status END,
		   cancelled_at = CASE WHEN rv.last_version <= EXCLUDED.last_version THEN EXCLUDED.cancelled_at ELSE rv.cancelled_at END,
		   last_version = GREATEST(rv.last_version, EXCLUDED.last_version)`,
		event.GetReservationId(), event.GetCopyId(), event.GetPatronId(),
		cancelledAt, aggregateVersion,
	)
	return err
}
