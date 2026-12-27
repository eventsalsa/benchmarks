package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	auditcqrs "github.com/example/library-loans/services/backend/internal/component/audit/infra/cqrs"
	billingcqrs "github.com/example/library-loans/services/backend/internal/component/billing/infra/cqrs"
	catalogcqrs "github.com/example/library-loans/services/backend/internal/component/catalog/infra/cqrs"
	lendingcqrs "github.com/example/library-loans/services/backend/internal/component/lending/infra/cqrs"
	patronscqrs "github.com/example/library-loans/services/backend/internal/component/patrons/infra/cqrs"
)

// ClassifyAllErrors maps domain refusals across all bounded contexts to command.Reject.
func ClassifyAllErrors(err error) error {
	if err == nil {
		return nil
	}
	for _, fn := range []func(error) error{
		patronscqrs.ClassifyError,
		catalogcqrs.ClassifyError,
		lendingcqrs.ClassifyError,
		billingcqrs.ClassifyError,
		auditcqrs.ClassifyError,
	} {
		if mapped := fn(err); command.IsRejected(mapped) {
			return mapped
		}
	}
	return err
}

// IsRetryableCommandError reports whether err is a transient OCC conflict safe to retry.
func IsRetryableCommandError(err error) bool {
	return patronscqrs.IsRetryable(err) ||
		catalogcqrs.IsRetryable(err) ||
		lendingcqrs.IsRetryable(err) ||
		billingcqrs.IsRetryable(err) ||
		auditcqrs.IsRetryable(err)
}

// NewCommandBus builds the canonical command pipeline with optional inner middlewares (e.g. test tracing).
func NewCommandBus(classify func(error) error, isRetryable func(error) bool, inner ...command.Middleware) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	classifyMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if mapped := classify(err); mapped != nil {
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
			return err != nil && !command.IsRejected(err) && isRetryable(err)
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

// NewQueryBus builds the canonical query pipeline blocking execution inside command scopes.
func NewQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(obsMW, query.DisallowInCommandMiddleware()))
}
