package persistence

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// ErrNotFound indicates a requested catalog copy was not found.
var ErrNotFound = errors.New("catalog copy not found")

// CopyFilter holds optional filters for listing catalog copies.
type CopyFilter struct {
	Status *string
	ISBN   *string
	Branch *string
	Limit  int
	Offset int
}

// QueryStore serves read-only queries against catalog.catalog_copies.
type QueryStore struct {
	roDB schemaiso.TxBeginner
}

// NewQueryStore returns a read-only catalog QueryStore.
func NewQueryStore(roDB schemaiso.TxBeginner) *QueryStore {
	return &QueryStore{roDB: roDB}
}

// GetCopy loads a single catalog copy view.
func (q *QueryStore) GetCopy(ctx context.Context, copyID string) (CopyRow, error) {
	var r CopyRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		scanErr := tx.QueryRow(txCtx, `
			SELECT copy_id, isbn, title, author, branch, status, current_loan_id, reason, registered_at, updated_at, version
			FROM catalog.catalog_copies
			WHERE copy_id = $1
		`, copyID).Scan(
			&r.CopyID, &r.ISBN, &r.Title, &r.Author, &r.Branch,
			&r.Status, &r.CurrentLoanID, &r.Reason, &r.RegisteredAt, &r.UpdatedAt, &r.Version,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return scanErr
	})
	return r, err
}

// ListCopies queries catalog copies using parameterized Squirrel predicates.
func (q *QueryStore) ListCopies(ctx context.Context, filter CopyFilter) ([]CopyRow, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	pred := sq.And{}
	if filter.Status != nil && *filter.Status != "" {
		pred = append(pred, sq.Eq{"status": *filter.Status})
	}
	if filter.ISBN != nil && *filter.ISBN != "" {
		pred = append(pred, sq.Eq{"isbn": *filter.ISBN})
	}
	if filter.Branch != nil && *filter.Branch != "" {
		pred = append(pred, sq.Eq{"branch": *filter.Branch})
	}

	countSQL, countArgs, err := psql.Select("COUNT(*)").From("catalog.catalog_copies").Where(pred).ToSql()
	if err != nil {
		return nil, 0, err
	}
	listSQL, listArgs, err := psql.Select(
		"copy_id", "isbn", "title", "author", "branch", "status",
		"current_loan_id", "reason", "registered_at", "updated_at", "version",
	).
		From("catalog.catalog_copies").
		Where(pred).
		OrderBy("registered_at DESC", "copy_id ASC").
		Limit(uint64(limit)).   //nolint:gosec // validated positive above
		Offset(uint64(offset)). //nolint:gosec // validated non-negative above
		ToSql()
	if err != nil {
		return nil, 0, err
	}

	var rows []CopyRow
	var total int
	err = schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&total); err != nil {
			return err
		}
		dbRows, err := tx.Query(txCtx, listSQL, listArgs...)
		if err != nil {
			return err
		}
		defer dbRows.Close()
		for dbRows.Next() {
			var r CopyRow
			if scanErr := dbRows.Scan(
				&r.CopyID, &r.ISBN, &r.Title, &r.Author, &r.Branch,
				&r.Status, &r.CurrentLoanID, &r.Reason, &r.RegisteredAt, &r.UpdatedAt, &r.Version,
			); scanErr != nil {
				return scanErr
			}
			rows = append(rows, r)
		}
		return dbRows.Err()
	})
	return rows, total, err
}
