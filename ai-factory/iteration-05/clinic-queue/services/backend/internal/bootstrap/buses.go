package bootstrap

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	consultationcqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/consultation/infra/cqrs"
	triagecqrs "github.com/eventsalsa/clinic-queue/services/backend/internal/component/triage/infra/cqrs"
)

func newCommandBus(opts Options) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, opts.ExtraCommandMiddleware...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  250 * time.Millisecond,
		RetryIf: func(err error) bool {
			if command.IsRejected(err) {
				return false
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return false
			}
			return true
		},
	}))

	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(classifyCommandError),
	)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}

func classifyCommandError(err error) error {
	if err == nil {
		return nil
	}
	if mapped := triagecqrs.ClassifyError(err); mapped != nil {
		return mapped
	}
	if mapped := consultationcqrs.ClassifyError(err); mapped != nil {
		return mapped
	}
	return err
}
