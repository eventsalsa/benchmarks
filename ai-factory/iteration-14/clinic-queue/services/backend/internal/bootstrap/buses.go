package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	concqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
)

// NewCommandBus builds the canonical command pipeline:
// Observability -> DisallowNestedCommand -> [inner fx middleware] -> ErrorClassifier -> Retry.
func NewCommandBus(inner ...command.Middleware) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	classifyMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if mapped := reccqrs.ClassifyError(err); mapped != nil {
			return mapped
		}
		if mapped := concqrs.ClassifyError(err); mapped != nil {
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
			return reccqrs.IsRetryable(err) || concqrs.IsRetryable(err)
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

// NewQueryBus builds the canonical query pipeline:
// Observability -> DisallowInCommand.
func NewQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
