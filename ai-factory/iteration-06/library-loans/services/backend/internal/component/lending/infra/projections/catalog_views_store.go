package projections

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type CatalogViewsStore struct {
	pool *pgxpool.Pool
}

func NewCatalogViewsStore(pool *pgxpool.Pool) *CatalogViewsStore {
	return &CatalogViewsStore{pool: pool}
}

func (s *CatalogViewsStore) ApplyCopyRegistered(
	ctx context.Context,
	event *publicevents.CopyRegistered,
	aggregateVersion int64,
) error {
	registeredAt, err := parseEventTimestamp(event.GetRegisteredAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.catalog_views AS cv
		   (copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at, updated_at, last_version)
		 VALUES ($1, $2, $3, 'available', '', '', NULL, NULL, $4, $5)
		 ON CONFLICT (copy_id) DO UPDATE SET
		   title = EXCLUDED.title,
		   isbn = EXCLUDED.isbn,
		   updated_at = CASE WHEN cv.last_version <= EXCLUDED.last_version THEN EXCLUDED.updated_at ELSE cv.updated_at END,
		   last_version = GREATEST(cv.last_version, EXCLUDED.last_version)`,
		event.GetCopyId(), event.GetTitle(), event.GetIsbn(), registeredAt, aggregateVersion,
	)
	return err
}

func (s *CatalogViewsStore) ApplyCopyCheckedOut(
	ctx context.Context,
	event *publicevents.CopyCheckedOut,
	aggregateVersion int64,
) error {
	checkedOutAt, err := parseEventTimestamp(event.GetCheckedOutAt())
	if err != nil {
		return err
	}
	dueAt, err := parseEventTimestamp(event.GetDueAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.catalog_views AS cv
		   (copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at, updated_at, last_version, active_reservation_id)
		 VALUES ($1, '', '', 'checked_out', $2, $3, $4, NULL, $5, $6, '')
		 ON CONFLICT (copy_id) DO UPDATE SET
		   status = EXCLUDED.status,
		   active_loan_id = EXCLUDED.active_loan_id,
		   active_patron_id = EXCLUDED.active_patron_id,
		   due_at = EXCLUDED.due_at,
		   active_reservation_id = '',
		   updated_at = EXCLUDED.updated_at,
		   last_version = EXCLUDED.last_version
		 WHERE cv.last_version <= EXCLUDED.last_version`,
		event.GetCopyId(), event.GetLoanId(), event.GetPatronId(), dueAt, checkedOutAt, aggregateVersion,
	)
	return err
}

func (s *CatalogViewsStore) ApplyLoanReturned(
	ctx context.Context,
	event *publicevents.LoanReturned,
	aggregateVersion int64,
) error {
	returnedAt, err := parseEventTimestamp(event.GetReturnedAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.catalog_views AS cv
		   (copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at, updated_at, last_version)
		 VALUES ($1, '', '', 'available', '', '', NULL, $2, $2, $3)
		 ON CONFLICT (copy_id) DO UPDATE SET
		   status = CASE WHEN cv.last_version = EXCLUDED.last_version AND cv.active_reservation_id <> '' THEN 'reserved' ELSE 'available' END,
		   active_reservation_id = CASE WHEN cv.last_version = EXCLUDED.last_version AND cv.active_reservation_id <> '' THEN cv.active_reservation_id ELSE '' END,
		   active_loan_id = '',
		   active_patron_id = '',
		   due_at = NULL,
		   last_returned_at = EXCLUDED.last_returned_at,
		   updated_at = EXCLUDED.updated_at,
		   last_version = EXCLUDED.last_version
		 WHERE cv.last_version <= EXCLUDED.last_version`,
		event.GetCopyId(), returnedAt, aggregateVersion,
	)
	return err
}

func (s *CatalogViewsStore) ApplyReservationReady(
	ctx context.Context,
	event *publicevents.ReservationReady,
	aggregateVersion int64,
) error {
	readyAt, err := parseEventTimestamp(event.GetReadyAt())
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if lockErr := lockCatalogCopy(ctx, tx, event.GetCopyId()); lockErr != nil {
			return lockErr
		}
		var cancelled bool
		if queryErr := tx.QueryRow(
			ctx,
			`SELECT EXISTS (
			   SELECT 1 FROM lending.catalog_cancelled_reservations
			   WHERE copy_id = $1 AND reservation_id = $2
			 )`,
			event.GetCopyId(), event.GetReservationId(),
		).Scan(&cancelled); queryErr != nil {
			return queryErr
		}
		if cancelled {
			return nil
		}
		_, execErr := tx.Exec(
			ctx,
			`INSERT INTO lending.catalog_views AS cv
			   (copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at, updated_at, last_version, active_reservation_id)
			 VALUES ($1, '', '', 'reserved', '', '', NULL, $2, $2, $3, $4)
			 ON CONFLICT (copy_id) DO UPDATE SET
			   status = 'reserved',
			   active_loan_id = '',
			   active_patron_id = '',
			   due_at = NULL,
			   active_reservation_id = EXCLUDED.active_reservation_id,
			   last_returned_at = EXCLUDED.last_returned_at,
			   updated_at = EXCLUDED.updated_at,
			   last_version = EXCLUDED.last_version
			 WHERE cv.last_version <= EXCLUDED.last_version`,
			event.GetCopyId(), readyAt, aggregateVersion, event.GetReservationId(),
		)
		return execErr
	})
}

func (s *CatalogViewsStore) ApplyReservationCancelled(
	ctx context.Context,
	event *publicevents.ReservationCancelled,
	aggregateVersion int64,
) error {
	cancelledAt, err := parseEventTimestamp(event.GetCancelledAt())
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if lockErr := lockCatalogCopy(ctx, tx, event.GetCopyId()); lockErr != nil {
			return lockErr
		}
		if _, err := tx.Exec(
			ctx,
			`INSERT INTO lending.catalog_cancelled_reservations (copy_id, reservation_id)
			 VALUES ($1, $2)
			 ON CONFLICT DO NOTHING`,
			event.GetCopyId(), event.GetReservationId(),
		); err != nil {
			return err
		}
		_, execErr := tx.Exec(
			ctx,
			`UPDATE lending.catalog_views AS cv
			 SET status = 'available',
			     active_reservation_id = '',
			     updated_at = $3,
			     last_version = $4
			 WHERE cv.copy_id = $1
			   AND cv.active_reservation_id = $2
			   AND cv.last_version <= $4`,
			event.GetCopyId(), event.GetReservationId(), cancelledAt, aggregateVersion,
		)
		return execErr
	})
}

func lockCatalogCopy(ctx context.Context, tx pgx.Tx, copyID string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, copyID)
	return err
}
