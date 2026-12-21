package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

type CatalogReadQueries struct {
	pool *pgxpool.Pool
}

func NewCatalogReadQueries(pool *pgxpool.Pool) *CatalogReadQueries {
	return &CatalogReadQueries{pool: pool}
}

func (q *CatalogReadQueries) ListCatalogCopies(ctx context.Context) (*queries.CatalogCopyList, error) {
	list := &queries.CatalogCopyList{}
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(
			ctx,
			`SELECT copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at
			 FROM lending.catalog_views ORDER BY copy_id`,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			view, scanErr := scanCatalogCopy(rows)
			if scanErr != nil {
				return scanErr
			}
			list.Copies = append(list.Copies, view)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (q *CatalogReadQueries) GetCatalogCopy(ctx context.Context, copyID string) (*queries.CatalogCopyView, error) {
	var view *queries.CatalogCopyView
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(
			ctx,
			`SELECT copy_id, title, isbn, status, active_loan_id, active_patron_id, due_at, last_returned_at
			 FROM lending.catalog_views WHERE copy_id = $1`,
			copyID,
		)
		found, err := scanCatalogCopy(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrCopyNotFound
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCatalogCopy(row rowScanner) (*queries.CatalogCopyView, error) {
	var copyID, title, isbn, status, activeLoanID, activePatronID string
	var dueAt, lastReturnedAt pgtype.Timestamptz
	if err := row.Scan(
		&copyID, &title, &isbn, &status, &activeLoanID, &activePatronID, &dueAt, &lastReturnedAt,
	); err != nil {
		return nil, err
	}
	return &queries.CatalogCopyView{
		CopyId:         copyID,
		Title:          title,
		Isbn:           isbn,
		Status:         status,
		ActiveLoanId:   activeLoanID,
		ActivePatronId: activePatronID,
		DueAt:          formatProjectionTime(dueAt),
		LastReturnedAt: formatProjectionTime(lastReturnedAt),
	}, nil
}

func formatProjectionTime(ts pgtype.Timestamptz) string {
	if !ts.Valid {
		return ""
	}
	return ts.Time.UTC().Format(time.RFC3339Nano)
}
