package bootstrap

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxPoolConns                  = 16
	idleInTransactionTimeoutParam = "30s"
)

func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = maxPoolConns
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = idleInTransactionTimeoutParam
	return pgxpool.NewWithConfig(ctx, cfg)
}
