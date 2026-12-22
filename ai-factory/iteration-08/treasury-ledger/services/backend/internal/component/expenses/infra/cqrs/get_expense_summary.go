package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/expenses/public"
	"treasury-ledger/backend/internal/component/expenses/public/queries"
)

const getExpenseSummarySQL = `
SELECT expense_id, submitter_id, amount_cents, description, status,
	approver_id, reason, receipt_ids
FROM expenses.expense_summaries
WHERE expense_id = $1`

type getExpenseSummaryHandler struct {
	db cqrspostgres.TxBeginner
}

func registerGetExpenseSummary(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	return query.Register[queries.GetExpenseSummary, queries.ExpenseSummary](bus, getExpenseSummaryHandler{db: db})
}

func (h getExpenseSummaryHandler) Handle(ctx context.Context, q queries.GetExpenseSummary) (queries.ExpenseSummary, error) {
	var summary queries.ExpenseSummary
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		scanErr := tx.QueryRow(txCtx, getExpenseSummarySQL, q.ExpenseID).Scan(
			&summary.ExpenseID,
			&summary.SubmitterID,
			&summary.AmountCents,
			&summary.Description,
			&summary.Status,
			&summary.ApproverID,
			&summary.Reason,
			&summary.ReceiptIDs,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrExpenseNotFound
		}
		return scanErr
	})
	if err != nil {
		return queries.ExpenseSummary{}, err
	}
	return summary, nil
}
