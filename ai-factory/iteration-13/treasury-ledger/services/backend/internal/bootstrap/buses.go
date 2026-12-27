package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
)

// InnerCommandMiddlewareGroup collects optional inner command middlewares
// (such as test-only choreo trace decorators) slotted between
// DisallowNestedCommandMiddleware and ErrorClassifierMiddleware.
const InnerCommandMiddlewareGroup = `group:"inner_command_middlewares"`

// CommandBusParams injects optional inner middlewares into the command bus constructor.
type CommandBusParams struct {
	fx.In
	InnerMiddlewares []command.Middleware `group:"inner_command_middlewares"`
}

// NewCommandBus builds the canonical command pipeline:
// ObservabilityMiddleware -> DisallowNestedCommandMiddleware -> [inner...] -> ErrorClassifierMiddleware -> RetryMiddleware.
func NewCommandBus(p CommandBusParams) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("command observability middleware: %w", err)
	}
	errClassMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		err = transferscqrs.ClassifyError(err)
		return ledgercqrs.ClassifyError(err)
	})
	if err != nil {
		return nil, fmt.Errorf("command error classifier middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		RetryIf: func(err error) bool {
			return err != nil &&
				!command.IsRejected(err) &&
				!errors.Is(err, context.Canceled) &&
				!errors.Is(err, context.DeadlineExceeded)
		},
		MaxAttempts: 3,
		BaseBackoff: 50 * time.Millisecond,
		MaxBackoff:  500 * time.Millisecond,
	})
	if err != nil {
		return nil, fmt.Errorf("command retry middleware: %w", err)
	}

	mws := make([]command.Middleware, 0, 4+len(p.InnerMiddlewares))
	mws = append(mws, obsMW, command.DisallowNestedCommandMiddleware())
	mws = append(mws, p.InnerMiddlewares...)
	mws = append(mws, errClassMW, retryMW)

	return command.NewBus(command.WithMiddleware(mws...))
}

// NewQueryBus builds the canonical query pipeline:
// ObservabilityMiddleware -> DisallowInCommandMiddleware.
func NewQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("query observability middleware: %w", err)
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
