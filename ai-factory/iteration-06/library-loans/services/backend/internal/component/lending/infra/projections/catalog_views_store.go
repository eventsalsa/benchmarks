package projections

import (
	"context"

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
		   (copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at, updated_at, last_version)
		 VALUES ($1, '', '', 'checked_out', $2, $3, $4, NULL, $5, $6)
		 ON CONFLICT (copy_id) DO UPDATE SET
		   status = EXCLUDED.status,
		   active_loan_id = EXCLUDED.active_loan_id,
		   active_patron_id = EXCLUDED.active_patron_id,
		   due_at = EXCLUDED.due_at,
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
		   status = 'available',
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
