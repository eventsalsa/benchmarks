package cqrs

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	queries "example.com/treasury-ledger/internal/component/ledger/public/queries/v1"
)

// GetAccountBalancesHandler reads account balance projections.
type GetAccountBalancesHandler struct {
	pool *pgxpool.Pool
}

// Handle implements query.Handler.
func (h *GetAccountBalancesHandler) Handle(ctx context.Context, q queries.GetAccountBalances) ([]queries.AccountBalance, error) {
	var out []queries.AccountBalance
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT account_id, currency, debit_total_minor, credit_total_minor, balance_minor
			FROM ledger.account_balances
			WHERE account_id = $1 AND ($2 = '' OR currency = $2)
			ORDER BY currency
		`, q.AccountID, q.Currency)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var balance queries.AccountBalance
			if err := rows.Scan(&balance.AccountID, &balance.Currency, &balance.DebitTotalMinor, &balance.CreditTotalMinor, &balance.BalanceMinor); err != nil {
				return err
			}
			out = append(out, balance)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, MapError(err)
	}
	if out == nil {
		out = []queries.AccountBalance{}
	}
	return out, nil
}
