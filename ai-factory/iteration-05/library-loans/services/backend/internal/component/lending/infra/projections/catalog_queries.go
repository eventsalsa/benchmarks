package projections

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	lendingpublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public"
	queriesv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// CatalogReader serves catalog_copies queries inside explicit read-only transactions.
type CatalogReader struct {
	pool *pgxpool.Pool
}

// NewCatalogReader constructs a read model reader over pool.
func NewCatalogReader(pool *pgxpool.Pool) *CatalogReader {
	return &CatalogReader{pool: pool}
}

// GetCopy returns a single cataloged copy or domain.ErrCopyNotFound.
func (r *CatalogReader) GetCopy(ctx context.Context, copyID string) (queriesv1.CopyView, error) {
	var view queriesv1.CopyView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			SELECT copy_id, isbn, title, status,
			       COALESCE(active_loan_id, ''), COALESCE(borrower_id, ''),
			       COALESCE(last_return_condition, ''), COALESCE(quarantine_reason, ''),
			       cataloged_by, version, updated_at
			FROM lending.catalog_copies
			WHERE copy_id = $1
		`, strings.TrimSpace(copyID))
		var err error
		view, err = scanCopyView(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return lendingpublic.ErrCopyNotFound
		}
		return err
	})
	return view, err
}

// ListCopies returns all cataloged copies ordered by copy_id.
func (r *CatalogReader) ListCopies(ctx context.Context) ([]queriesv1.CopyView, error) {
	views := make([]queriesv1.CopyView, 0)
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT copy_id, isbn, title, status,
			       COALESCE(active_loan_id, ''), COALESCE(borrower_id, ''),
			       COALESCE(last_return_condition, ''), COALESCE(quarantine_reason, ''),
			       cataloged_by, version, updated_at
			FROM lending.catalog_copies
			ORDER BY copy_id
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			view, scanErr := scanCopyView(rows)
			if scanErr != nil {
				return scanErr
			}
			views = append(views, view)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return views, nil
}

func scanCopyView(row pgx.Row) (queriesv1.CopyView, error) {
	var (
		view      queriesv1.CopyView
		updatedAt time.Time
	)
	err := row.Scan(
		&view.CopyID,
		&view.ISBN,
		&view.Title,
		&view.Status,
		&view.ActiveLoanID,
		&view.BorrowerID,
		&view.LastReturnCondition,
		&view.QuarantineReason,
		&view.CatalogedBy,
		&view.Version,
		&updatedAt,
	)
	if err != nil {
		return queriesv1.CopyView{}, err
	}
	view.UpdatedAt = updatedAt.UTC().Format(time.RFC3339Nano)
	return view, nil
}
