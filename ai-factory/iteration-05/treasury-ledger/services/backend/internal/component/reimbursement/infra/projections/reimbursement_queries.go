package projections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
)

func GetReimbursement(
	ctx context.Context,
	tx pgx.Tx,
	reimbursementID string,
) (reimbursementqueries.ReimbursementSummaryV1, error) {
	var (
		out         reimbursementqueries.ReimbursementSummaryV1
		settledAt   pgtype.Timestamptz
		failedAt    pgtype.Timestamptz
		requestedAt pgtype.Timestamptz
	)
	err := tx.QueryRow(ctx, `
		SELECT reimbursement_id, expense_id, employee_id, currency, amount_cents, cost_center, status,
		       bank_reference, settled_at, failure_reason, failed_at, requested_at, version
		FROM reimbursement.reimbursement_summaries
		WHERE reimbursement_id = $1
	`, reimbursementID).Scan(
		&out.ReimbursementID,
		&out.ExpenseID,
		&out.EmployeeID,
		&out.Currency,
		&out.AmountCents,
		&out.CostCenter,
		&out.Status,
		&out.BankReference,
		&settledAt,
		&out.FailureReason,
		&failedAt,
		&requestedAt,
		&out.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return reimbursementqueries.ReimbursementSummaryV1{}, reimbursementqueries.ErrReimbursementNotFound
	}
	if err != nil {
		return reimbursementqueries.ReimbursementSummaryV1{}, err
	}
	if settledAt.Valid {
		value := settledAt.Time
		out.SettledAt = &value
	}
	if failedAt.Valid {
		value := failedAt.Time
		out.FailedAt = &value
	}
	if requestedAt.Valid {
		value := requestedAt.Time
		out.RequestedAt = &value
	}
	return out, nil
}
