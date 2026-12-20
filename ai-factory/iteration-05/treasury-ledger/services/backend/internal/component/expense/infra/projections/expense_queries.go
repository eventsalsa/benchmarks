package projections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
)

func GetExpense(ctx context.Context, tx pgx.Tx, expenseID string) (expensequeries.ExpenseSummaryV1, error) {
	var (
		out        expensequeries.ExpenseSummaryV1
		approvedAt pgtype.Timestamptz
		rejectedAt pgtype.Timestamptz
	)
	err := tx.QueryRow(ctx, `
		SELECT expense_id, employee_id, status, currency, description, total_cents,
		       approver_id, approved_at, cost_center, rejection_reason, rejected_at, version
		FROM expense.expense_summaries
		WHERE expense_id = $1
	`, expenseID).Scan(
		&out.ExpenseID,
		&out.EmployeeID,
		&out.Status,
		&out.Currency,
		&out.Description,
		&out.TotalCents,
		&out.ApproverID,
		&approvedAt,
		&out.CostCenter,
		&out.RejectionReason,
		&rejectedAt,
		&out.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return expensequeries.ExpenseSummaryV1{}, expensequeries.ErrExpenseNotFound
	}
	if err != nil {
		return expensequeries.ExpenseSummaryV1{}, err
	}
	if approvedAt.Valid {
		value := approvedAt.Time
		out.ApprovedAt = &value
	}
	if rejectedAt.Valid {
		value := rejectedAt.Time
		out.RejectedAt = &value
	}
	return out, nil
}
