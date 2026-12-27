package cqrsbus

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"
)

// CmdFunc adapts a function to command.Handler[C].
type CmdFunc[C any] func(ctx context.Context, cmd C) error

// Handle implements command.Handler[C].
func (f CmdFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

// QryFunc adapts a function to query.Handler[Q, R].
type QryFunc[Q any, R any] func(ctx context.Context, q Q) (R, error)

// Handle implements query.Handler[Q, R].
func (f QryFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// NewCommandBus builds the canonical eventsalsa command bus pipeline:
// Observability -> DisallowNested -> [inner...] -> ErrorClassifier -> Retry.
func NewCommandBus(classify func(error) error, inner ...command.Middleware) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	classifyMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if classify != nil {
			if mapped := classify(err); mapped != nil {
				return mapped
			}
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
		RetryIf:     func(err error) bool { return errors.Is(err, persistence.ErrConcurrencyConflict) },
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

// NewQueryBus builds the canonical eventsalsa query bus pipeline:
// Observability -> DisallowInCommand.
func NewQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
