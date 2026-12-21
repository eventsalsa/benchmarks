package cqrs

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/projections"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/queries"
)

// QueryHandlers handles Payout read-side queries using explicit read-only transactions.
type QueryHandlers struct {
	db     cqrspostgres.TxBeginner
	reader *projections.PayoutLedgerReader
}

// NewQueryHandlers constructs Payout query handlers.
func NewQueryHandlers(db cqrspostgres.TxBeginner, reader *projections.PayoutLedgerReader) *QueryHandlers {
	return &QueryHandlers{db: db, reader: reader}
}

// Register registers Payout query handlers on bus.
func (h *QueryHandlers) Register(bus *query.Bus) {
	query.MustRegister(bus, query.Func[queries.GetPayoutLedger, queries.PayoutLedgerEntry](h.GetPayoutLedger))
	query.MustRegister(bus, query.Func[queries.ListPayoutLedger, []queries.PayoutLedgerEntry](h.ListPayoutLedger))
}

// GetPayoutLedger loads one payout ledger row inside InReadTx.
func (h *QueryHandlers) GetPayoutLedger(ctx context.Context, q queries.GetPayoutLedger) (queries.PayoutLedgerEntry, error) {
	var entry queries.PayoutLedgerEntry
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, loadErr := h.reader.GetTx(txCtx, tx, q.PayoutID)
		if loadErr != nil {
			return loadErr
		}
		entry = loaded
		return nil
	})
	if err != nil {
		return queries.PayoutLedgerEntry{}, err
	}
	return entry, nil
}

// ListPayoutLedger loads all payout ledger rows inside InReadTx.
func (h *QueryHandlers) ListPayoutLedger(ctx context.Context, _ queries.ListPayoutLedger) ([]queries.PayoutLedgerEntry, error) {
	var entries []queries.PayoutLedgerEntry
	err := cqrspostgres.InReadTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		loaded, loadErr := h.reader.ListTx(txCtx, tx)
		if loadErr != nil {
			return loadErr
		}
		entries = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}
