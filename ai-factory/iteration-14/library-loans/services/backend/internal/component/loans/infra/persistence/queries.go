package persistence

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// ErrNotFound indicates a requested loan was not found.
var ErrNotFound = errors.New("loan not found")

// QueryStore serves read-only queries against loans.patron_loans.
type QueryStore struct {
	roDB schemaiso.TxBeginner
}

// NewQueryStore returns a read-only loans QueryStore.
func NewQueryStore(roDB schemaiso.TxBeginner) *QueryStore {
	return &QueryStore{roDB: roDB}
}

// GetLoan loads a single loan view.
func (q *QueryStore) GetLoan(ctx context.Context, loanID string) (LoanRow, error) {
	var r LoanRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		scanErr := tx.QueryRow(txCtx, `
			SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at, returned_at, overdue_days, damaged, version
			FROM loans.patron_loans
			WHERE loan_id = $1
		`, loanID).Scan(
			&r.LoanID, &r.PatronID, &r.CopyID, &r.Status,
			&r.CheckedOutAt, &r.DueAt, &r.ReturnedAt, &r.OverdueDays, &r.Damaged, &r.Version,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return scanErr
	})
	return r, err
}

// ListPatronLoans queries loans belonging to a patron with optional status filter.
func (q *QueryStore) ListPatronLoans(ctx context.Context, patronID string, status *string, limit, offset int) ([]LoanRow, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	pred := sq.And{sq.Eq{"patron_id": patronID}}
	if status != nil && *status != "" {
		pred = append(pred, sq.Eq{"status": *status})
	}
	countSQL, countArgs, err := psql.Select("COUNT(*)").From("loans.patron_loans").Where(pred).ToSql()
	if err != nil {
		return nil, 0, err
	}
	listSQL, listArgs, err := psql.Select(
		"loan_id", "patron_id", "copy_id", "status", "checked_out_at",
		"due_at", "returned_at", "overdue_days", "damaged", "version",
	).
		From("loans.patron_loans").
		Where(pred).
		OrderBy("checked_out_at DESC", "loan_id ASC").
		Limit(uint64(limit)).   //nolint:gosec // validated positive above
		Offset(uint64(offset)). //nolint:gosec // validated non-negative above
		ToSql()
	if err != nil {
		return nil, 0, err
	}

	var rows []LoanRow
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
			var r LoanRow
			if scanErr := dbRows.Scan(
				&r.LoanID, &r.PatronID, &r.CopyID, &r.Status,
				&r.CheckedOutAt, &r.DueAt, &r.ReturnedAt, &r.OverdueDays, &r.Damaged, &r.Version,
			); scanErr != nil {
				return scanErr
			}
			rows = append(rows, r)
		}
		return dbRows.Err()
	})
	return rows, total, err
}
