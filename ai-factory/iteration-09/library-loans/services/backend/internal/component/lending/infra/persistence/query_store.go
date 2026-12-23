package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// QueryStore serves read-side views through explicit read-only transactions.
type QueryStore struct {
	pool   *pgxpool.Pool
	crypto *CryptoSuite
}

func NewQueryStore(pool *pgxpool.Pool, crypto *CryptoSuite) *QueryStore {
	return &QueryStore{pool: pool, crypto: crypto}
}

func (s *QueryStore) inReadTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
