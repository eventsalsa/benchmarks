package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/migrations"
)

// poolMaxConns leaves headroom for outbox forwarding and subscriber workers
// within PostgreSQL's default connection budget.
const poolMaxConns = 12

// NewPool constructs the shared pgx pool configured for PgBouncer-compatible
// QueryExecModeExec execution.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = poolMaxConns
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	return pool, nil
}

// Migrate applies the embedded lending schema.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, migrations.SchemaSQL()); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	return nil
}
