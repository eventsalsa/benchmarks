package cqrs

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	queries "example.com/treasury-ledger/internal/component/ledger/public/queries/v1"
)

// GetLedgerPostingHandler reads ledger posting projections.
type GetLedgerPostingHandler struct {
	pool *pgxpool.Pool
}

// Handle implements query.Handler.
func (h *GetLedgerPostingHandler) Handle(ctx context.Context, q queries.GetLedgerPosting) (queries.LedgerPosting, error) {
	var out queries.LedgerPosting
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		posting, err := scanLedgerPosting(tx.QueryRow(ctx, `
			SELECT transfer_id, debit_account_id, credit_account_id, amount_minor, currency, settled_at, posted_at
			FROM ledger.ledger_postings
			WHERE transfer_id = $1
		`, q.TransferID))
		if err != nil {
			return err
		}
		out = posting
		return nil
	})
	if err != nil {
		return queries.LedgerPosting{}, MapError(err)
	}
	return out, nil
}
