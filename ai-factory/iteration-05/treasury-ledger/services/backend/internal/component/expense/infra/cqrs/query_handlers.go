package cqrs

import (
	"context"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
)

type ExpenseSummaryReader func(ctx context.Context, tx pgx.Tx, expenseID string) (expensequeries.ExpenseSummaryV1, error)

type GetExpenseHandler struct {
	db   cqrspostgres.TxBeginner
	read ExpenseSummaryReader
}

func NewGetExpenseHandler(db cqrspostgres.TxBeginner, read ExpenseSummaryReader) *GetExpenseHandler {
	return &GetExpenseHandler{db: db, read: read}
}

func (h *GetExpenseHandler) Handle(ctx context.Context, q expensequeries.GetExpenseV1) (expensequeries.ExpenseSummaryV1, error) {
	var summary expensequeries.ExpenseSummaryV1
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		var readErr error
		summary, readErr = h.read(txCtx, tx, q.ExpenseID)
		return readErr
	})
	if err != nil {
		return expensequeries.ExpenseSummaryV1{}, err
	}
	return summary, nil
}

var _ query.Handler[expensequeries.GetExpenseV1, expensequeries.ExpenseSummaryV1] = (*GetExpenseHandler)(nil)
