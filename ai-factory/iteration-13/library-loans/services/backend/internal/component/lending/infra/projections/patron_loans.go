// Package projections implements inline read-model updaters for lending.
package projections

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
)

// PatronLoansProjector maintains lending.patron_loans inline inside write transactions.
type PatronLoansProjector struct{}

// UpsertLoan writes or updates a loan row in lending.patron_loans.
func (PatronLoansProjector) UpsertLoan(ctx context.Context, tx pgx.Tx, l domain.Loan, version int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO lending.patron_loans (
			loan_id, patron_id, copy_id, status, checked_out_at, due_at,
			returned_at, return_condition, overdue_days, notes, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (loan_id) DO UPDATE SET
			status           = EXCLUDED.status,
			returned_at      = EXCLUDED.returned_at,
			return_condition = EXCLUDED.return_condition,
			overdue_days     = EXCLUDED.overdue_days,
			notes            = EXCLUDED.notes,
			version          = EXCLUDED.version
	`, l.LoanID, l.PatronID, l.CopyID, l.Status, l.CheckedOutAt, l.DueAt,
		l.ReturnedAt, l.ReturnCondition, l.OverdueDays, l.Notes, version)
	return err
}
