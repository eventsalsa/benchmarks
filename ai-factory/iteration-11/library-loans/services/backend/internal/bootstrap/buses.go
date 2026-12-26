package bootstrap

import (
	"context"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	auditpg "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	catalogpg "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	finescqrs "github.com/example/library-loans/services/backend/internal/component/fines/infra/cqrs"
	finespg "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	loanscqrs "github.com/example/library-loans/services/backend/internal/component/loans/infra/cqrs"
	loanspg "github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
	patronspg "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
)

type Buses struct {
	Command *command.Bus
	Query   *query.Bus
}

func classifyAllErrors(err error) error {
	for _, fn := range []func(error) error{
		patronscqrs.ClassifyError,
		catalogcqrs.ClassifyError,
		loanscqrs.ClassifyError,
		finescqrs.ClassifyError,
	} {
		out := fn(err)
		if !errors.Is(out, err) || command.IsRejected(out) {
			return out
		}
	}
	return err
}

func NewBuses(pool *pgxpool.Pool, enc *EncryptionComponents, logger watermill.LoggerAdapter, extraCmdMW ...command.Middleware) (*Buses, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("command observability middleware: %w", err)
	}
	classifierMW, err := command.ErrorClassifierMiddleware(classifyAllErrors)
	if err != nil {
		return nil, fmt.Errorf("command error classifier middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		RetryIf: func(err error) bool {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return false
			}
			if errors.Is(err, encryption.ErrKeyConflict) {
				return true
			}
			var pgErr *pgconn.PgError
			return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
		},
	})
	if err != nil {
		return nil, fmt.Errorf("command retry middleware: %w", err)
	}

	mws := []command.Middleware{obsMW, command.DisallowNestedCommandMiddleware()}
	mws = append(mws, extraCmdMW...)
	mws = append(mws, classifierMW, retryMW)

	cb, err := command.NewBus(command.WithMiddleware(mws...))
	if err != nil {
		return nil, fmt.Errorf("new command bus: %w", err)
	}

	qObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("query observability middleware: %w", err)
	}
	qb, err := query.NewBus(query.WithMiddleware(qObsMW, query.DisallowInCommandMiddleware()))
	if err != nil {
		return nil, fmt.Errorf("new query bus: %w", err)
	}

	outbox := PublishOutbox(logger)

	patronRepo := patronspg.NewPatronRepository(pool, enc.KeyStore, enc.Envelope, enc.CachingKeyring, enc.EmailHasher, outbox)
	catalogRepo := catalogpg.NewCatalogRepository(pool, outbox)
	loanRepo := loanspg.NewLoanRepository(pool, outbox)
	fineRepo := finespg.NewFineRepository(pool, outbox)
	auditRepo := auditpg.NewAuditRepository(pool)

	patronscqrs.Register(cb, qb, patronRepo)
	catalogcqrs.Register(cb, qb, catalogRepo)
	loanscqrs.Register(cb, qb, loanRepo)
	finescqrs.Register(cb, qb, fineRepo)
	auditcqrs.Register(cb, qb, auditRepo)

	return &Buses{Command: cb, Query: qb}, nil
}
