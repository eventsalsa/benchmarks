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

type LateFeeReadQueries struct {
	pool *pgxpool.Pool
}

func NewLateFeeReadQueries(pool *pgxpool.Pool) *LateFeeReadQueries {
	return &LateFeeReadQueries{pool: pool}
}

func (q *LateFeeReadQueries) ListLateFees(ctx context.Context) (*queries.LateFeeList, error) {
	list := &queries.LateFeeList{}
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(
			ctx,
			`SELECT loan_id, copy_id, patron_id, days_overdue, amount_cents, assessed_at
			 FROM lending.late_fees ORDER BY loan_id`,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			view, scanErr := scanLateFee(rows)
			if scanErr != nil {
				return scanErr
			}
			list.LateFees = append(list.LateFees, view)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

func (q *LateFeeReadQueries) GetLateFee(ctx context.Context, loanID string) (*queries.LateFeeView, error) {
	var view *queries.LateFeeView
	err := InReadTx(ctx, q.pool, func(ctx context.Context, tx pgx.Tx) error {
		row := tx.QueryRow(
			ctx,
			`SELECT loan_id, copy_id, patron_id, days_overdue, amount_cents, assessed_at
			 FROM lending.late_fees WHERE loan_id = $1`,
			loanID,
		)
		found, err := scanLateFee(row)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrLateFeeNotFound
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

func scanLateFee(row rowScanner) (*queries.LateFeeView, error) {
	var loanID, copyID, patronID string
	var daysOverdue, amountCents int64
	var assessedAt pgtype.Timestamptz
	if err := row.Scan(&loanID, &copyID, &patronID, &daysOverdue, &amountCents, &assessedAt); err != nil {
		return nil, err
	}
	return &queries.LateFeeView{
		LoanId:      loanID,
		CopyId:      copyID,
		PatronId:    patronID,
		DaysOverdue: daysOverdue,
		AmountCents: amountCents,
		AssessedAt:  formatProjectionTime(assessedAt),
	}, nil
}
