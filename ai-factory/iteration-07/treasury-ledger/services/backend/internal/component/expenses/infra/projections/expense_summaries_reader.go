package projections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/queries"
)

// ExpenseSummaryReader reads expenses.expense_summaries inside explicit transactions.
type ExpenseSummaryReader struct{}

// NewExpenseSummaryReader builds a read repository for expense summaries.
func NewExpenseSummaryReader() *ExpenseSummaryReader {
	return &ExpenseSummaryReader{}
}

// GetTx reads one expense summary using tx.
func (r *ExpenseSummaryReader) GetTx(ctx context.Context, tx pgx.Tx, expenseID string) (queries.ExpenseSummary, error) {
	row := tx.QueryRow(ctx, `
		SELECT expense_id, submitter_id, title, amount_cents, currency, cost_center, status,
			approver_id, rejection_reason, receipt_count, version, updated_at
		FROM expenses.expense_summaries
		WHERE expense_id = $1`, expenseID)

	var summary queries.ExpenseSummary
	if err := row.Scan(
		&summary.ExpenseID,
		&summary.SubmitterID,
		&summary.Title,
		&summary.AmountCents,
		&summary.Currency,
		&summary.CostCenter,
		&summary.Status,
		&summary.ApproverID,
		&summary.RejectionReason,
		&summary.ReceiptCount,
		&summary.Version,
		&summary.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return queries.ExpenseSummary{}, public.ErrExpenseNotFound
		}
		return queries.ExpenseSummary{}, err
	}
	return summary, nil
}

// ListTx reads all expense summaries using tx.
func (r *ExpenseSummaryReader) ListTx(ctx context.Context, tx pgx.Tx) ([]queries.ExpenseSummary, error) {
	rows, err := tx.Query(ctx, `
		SELECT expense_id, submitter_id, title, amount_cents, currency, cost_center, status,
			approver_id, rejection_reason, receipt_count, version, updated_at
		FROM expenses.expense_summaries
		ORDER BY expense_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	summaries := make([]queries.ExpenseSummary, 0)
	for rows.Next() {
		var summary queries.ExpenseSummary
		if scanErr := rows.Scan(
			&summary.ExpenseID,
			&summary.SubmitterID,
			&summary.Title,
			&summary.AmountCents,
			&summary.Currency,
			&summary.CostCenter,
			&summary.Status,
			&summary.ApproverID,
			&summary.RejectionReason,
			&summary.ReceiptCount,
			&summary.Version,
			&summary.UpdatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		summaries = append(summaries, summary)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	return summaries, nil
}
