package cqrs

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/expenses/public/queries"
)

const listExpenseSummariesSQL = `
SELECT expense_id, submitter_id, amount_cents, description, status,
	approver_id, reason, receipt_ids
FROM expenses.expense_summaries
ORDER BY expense_id ASC`

type listExpenseSummariesHandler struct {
	db cqrspostgres.TxBeginner
}

func registerListExpenseSummaries(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	return query.Register[queries.ListExpenseSummaries, []queries.ExpenseSummary](bus, listExpenseSummariesHandler{db: db})
}

func (h listExpenseSummariesHandler) Handle(ctx context.Context, _ queries.ListExpenseSummaries) ([]queries.ExpenseSummary, error) {
	summaries := make([]queries.ExpenseSummary, 0)
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		rows, queryErr := tx.Query(txCtx, listExpenseSummariesSQL)
		if queryErr != nil {
			return queryErr
		}
		defer rows.Close()

		for rows.Next() {
			var summary queries.ExpenseSummary
			if scanErr := rows.Scan(
				&summary.ExpenseID,
				&summary.SubmitterID,
				&summary.AmountCents,
				&summary.Description,
				&summary.Status,
				&summary.ApproverID,
				&summary.Reason,
				&summary.ReceiptIDs,
			); scanErr != nil {
				return scanErr
			}
			summaries = append(summaries, summary)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return summaries, nil
}
