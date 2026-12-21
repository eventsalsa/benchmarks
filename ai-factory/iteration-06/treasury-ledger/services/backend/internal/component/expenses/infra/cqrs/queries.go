package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/queries"
)

// RegisterQueries binds read-side expenses queries against expense_summaries.
func RegisterQueries(bus *query.Bus, pool *pgxpool.Pool) error {
	return query.Register[*queries.GetExpense, *queries.ExpenseSummary](bus, query.Func[*queries.GetExpense, *queries.ExpenseSummary](
		func(ctx context.Context, q *queries.GetExpense) (*queries.ExpenseSummary, error) {
			return getExpense(ctx, pool, q.GetExpenseId())
		},
	))
}

func getExpense(ctx context.Context, pool *pgxpool.Pool, expenseID string) (*queries.ExpenseSummary, error) {
	var row *queries.ExpenseSummary
	err := cqrspostgres.InReadTx(ctx, pool, func(txCtx context.Context, tx pgx.Tx) error {
		var summary queries.ExpenseSummary
		scanErr := tx.QueryRow(txCtx, `
			SELECT expense_id, employee_id, amount_cents, currency, description, status,
			       receipt_count, approver_id, rejection_reason, submitted_at, approved_at,
			       rejected_at, version, cost_center
			FROM expenses.expense_summaries
			WHERE expense_id = $1
		`, expenseID).Scan(
			&summary.ExpenseId,
			&summary.EmployeeId,
			&summary.AmountCents,
			&summary.Currency,
			&summary.Description,
			&summary.Status,
			&summary.ReceiptCount,
			&summary.ApproverId,
			&summary.RejectionReason,
			&summary.SubmittedAt,
			&summary.ApprovedAt,
			&summary.RejectedAt,
			&summary.Version,
			&summary.CostCenter,
		)
		if scanErr != nil {
			if errors.Is(scanErr, pgx.ErrNoRows) {
				return public.ErrExpenseNotFound
			}
			return scanErr
		}
		row = &summary
		return nil
	})
	if err != nil {
		return nil, err
	}
	return row, nil
}
