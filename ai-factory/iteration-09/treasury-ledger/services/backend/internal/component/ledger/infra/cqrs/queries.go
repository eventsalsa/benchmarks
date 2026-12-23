package cqrs

import (
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5/pgxpool"

	queries "example.com/treasury-ledger/internal/component/ledger/public/queries/v1"
)

// RegisterQueries binds ledger public queries onto the query bus.
func RegisterQueries(bus *query.Bus, pool *pgxpool.Pool) error {
	if err := query.Register[queries.GetLedgerPosting, queries.LedgerPosting](bus, &GetLedgerPostingHandler{pool: pool}); err != nil {
		return err
	}
	return query.Register[queries.GetAccountBalances, []queries.AccountBalance](bus, &GetAccountBalancesHandler{pool: pool})
}
