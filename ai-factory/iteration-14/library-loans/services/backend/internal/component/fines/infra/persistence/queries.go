package persistence

import (
	"context"
	"errors"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// ErrNotFound indicates a requested fine was not found.
var ErrNotFound = errors.New("fine not found")

// QueryStore serves read-only queries against fines.patron_fines.
type QueryStore struct {
	roDB schemaiso.TxBeginner
}

// NewQueryStore returns a read-only fines QueryStore.
func NewQueryStore(roDB schemaiso.TxBeginner) *QueryStore {
	return &QueryStore{roDB: roDB}
}

// GetFine loads a single fine view.
func (q *QueryStore) GetFine(ctx context.Context, fineID string) (FineRow, error) {
	var r FineRow
	err := schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		scanErr := tx.QueryRow(txCtx, `
			SELECT fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents, currency, status, waive_reason, assessed_at, settled_at, version
			FROM fines.patron_fines
			WHERE fine_id = $1
		`, fineID).Scan(
			&r.FineID, &r.LoanID, &r.PatronID, &r.CopyID, &r.OverdueDays,
			&r.AmountCents, &r.Currency, &r.Status, &r.WaiveReason, &r.AssessedAt, &r.SettledAt, &r.Version,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return scanErr
	})
	return r, err
}

// ListPatronFines queries fines belonging to a patron with optional status filter.
func (q *QueryStore) ListPatronFines(ctx context.Context, patronID string, status *string, limit, offset int) ([]FineRow, int, error) {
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
	countSQL, countArgs, err := psql.Select("COUNT(*)").From("fines.patron_fines").Where(pred).ToSql()
	if err != nil {
		return nil, 0, err
	}
	listSQL, listArgs, err := psql.Select(
		"fine_id", "loan_id", "patron_id", "copy_id", "overdue_days",
		"amount_cents", "currency", "status", "waive_reason", "assessed_at", "settled_at", "version",
	).
		From("fines.patron_fines").
		Where(pred).
		OrderBy("assessed_at DESC", "fine_id ASC").
		Limit(uint64(limit)).   //nolint:gosec // validated positive above
		Offset(uint64(offset)). //nolint:gosec // validated non-negative above
		ToSql()
	if err != nil {
		return nil, 0, err
	}

	var rows []FineRow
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
			var r FineRow
			if scanErr := dbRows.Scan(
				&r.FineID, &r.LoanID, &r.PatronID, &r.CopyID, &r.OverdueDays,
				&r.AmountCents, &r.Currency, &r.Status, &r.WaiveReason, &r.AssessedAt, &r.SettledAt, &r.Version,
			); scanErr != nil {
				return scanErr
			}
			rows = append(rows, r)
		}
		return dbRows.Err()
	})
	return rows, total, err
}
