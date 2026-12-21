package cqrs

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/infra/projections"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/queries"
)

// QueryHandlers handles Expense read-side queries using explicit read-only transactions.
type QueryHandlers struct {
	db     cqrspostgres.TxBeginner
	reader *projections.ExpenseSummaryReader
}

// NewQueryHandlers constructs Expense query handlers.
func NewQueryHandlers(db cqrspostgres.TxBeginner, reader *projections.ExpenseSummaryReader) *QueryHandlers {
	return &QueryHandlers{db: db, reader: reader}
}

// Register registers Expense query handlers on bus.
func (h *QueryHandlers) Register(bus *query.Bus) {
	query.MustRegister(bus, query.Handler[queries.GetExpenseSummary, queries.ExpenseSummary](query.Func[queries.GetExpenseSummary, queries.ExpenseSummary](h.GetExpenseSummary)))
	query.MustRegister(bus, query.Handler[queries.ListExpenseSummaries, []queries.ExpenseSummary](query.Func[queries.ListExpenseSummaries, []queries.ExpenseSummary](h.ListExpenseSummaries)))
}

// GetExpenseSummary loads one expense summary inside InReadTx.
func (h *QueryHandlers) GetExpenseSummary(ctx context.Context, q queries.GetExpenseSummary) (queries.ExpenseSummary, error) {
	var summary queries.ExpenseSummary
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, loadErr := h.reader.GetTx(txCtx, tx, q.ExpenseID)
		if loadErr != nil {
			return loadErr
		}
		summary = loaded
		return nil
	})
	if err != nil {
		return queries.ExpenseSummary{}, err
	}
	return summary, nil
}

// ListExpenseSummaries loads all expense summaries inside InReadTx.
func (h *QueryHandlers) ListExpenseSummaries(ctx context.Context, _ queries.ListExpenseSummaries) ([]queries.ExpenseSummary, error) {
	var summaries []queries.ExpenseSummary
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, loadErr := h.reader.ListTx(txCtx, tx)
		if loadErr != nil {
			return loadErr
		}
		summaries = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return summaries, nil
}
