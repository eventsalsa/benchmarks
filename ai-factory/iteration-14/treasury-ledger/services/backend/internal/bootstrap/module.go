package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
)

// NewLogger constructs a structured JSON slog.Logger configured at level.
func NewLogger(level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
	}))
}

// NewPool creates a pgxpool.Pool with explicit maxConns, PgBouncer-safe Exec mode,
// and idle_in_transaction_session_timeout.
func NewPool(ctx context.Context, dsn string, maxConns int32, idleInTxTimeout time.Duration) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres DSN: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = fmt.Sprintf("%dms", idleInTxTimeout.Milliseconds())
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres pool: %w", err)
	}
	return pool, nil
}

// CommandMiddlewareParams collects optional inner command middlewares via fx value group.
type CommandMiddlewareParams struct {
	fx.In
	Inner []command.Middleware `group:"command_inner_mw"`
}

// NewCommandBus builds the canonical command bus pipeline:
// ObservabilityMiddleware -> DisallowNestedCommandMiddleware -> [inner] -> ErrorClassifierMiddleware -> RetryMiddleware.
func NewCommandBus(inner ...command.Middleware) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	classifyMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if mapped := transferscqrs.ClassifyError(err); mapped != nil {
			return mapped
		}
		if mapped := ledgercqrs.ClassifyError(err); mapped != nil {
			return mapped
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  25 * time.Millisecond,
		RetryIf: func(err error) bool {
			return transferscqrs.IsRetryable(err) || ledgercqrs.IsRetryable(err)
		},
	})
	if err != nil {
		return nil, err
	}

	mws := []command.Middleware{
		obsMW,
		command.DisallowNestedCommandMiddleware(),
	}
	for _, mw := range inner {
		if mw != nil {
			mws = append(mws, mw)
		}
	}
	mws = append(mws, classifyMW, retryMW)
	return command.NewBus(command.WithMiddleware(mws...))
}

// NewQueryBus builds the canonical query bus pipeline:
// ObservabilityMiddleware -> DisallowInCommandMiddleware.
func NewQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
