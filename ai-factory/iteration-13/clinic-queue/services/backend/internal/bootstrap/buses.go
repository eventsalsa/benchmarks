package bootstrap

import (
	"fmt"
	"time"

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	concqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
)

// CommandBusParams collects optional inner command middlewares via an fx value group.
type CommandBusParams struct {
	fx.In
	InnerMiddlewares []command.Middleware `group:"command_middlewares"`
}

func newCommandBus(p CommandBusParams) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("command observability middleware: %w", err)
	}
	classifyMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if mapped := reccqrs.ClassifyError(err); mapped != err {
			return mapped
		}
		if mapped := concqrs.ClassifyError(err); mapped != err {
			return mapped
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("command classifier middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  25 * time.Millisecond,
		RetryIf: func(err error) bool {
			return reccqrs.IsRetryable(err) || concqrs.IsRetryable(err)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("command retry middleware: %w", err)
	}

	mws := []command.Middleware{
		obsMW,
		command.DisallowNestedCommandMiddleware(),
	}
	for _, mw := range p.InnerMiddlewares {
		if mw != nil {
			mws = append(mws, mw)
		}
	}
	mws = append(mws, classifyMW, retryMW)
	return command.NewBus(command.WithMiddleware(mws...))
}

func newQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, fmt.Errorf("query observability middleware: %w", err)
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
