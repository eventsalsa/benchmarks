package bootstrap

import (
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	consultationcqrs "clinicqueue/internal/component/consultation/infra/cqrs"
	receptioncqrs "clinicqueue/internal/component/reception/infra/cqrs"
)

func classifyCommandError(err error) error {
	if err == nil || command.IsRejected(err) {
		return err
	}
	if classified := receptioncqrs.ClassifyError(err); command.IsRejected(classified) {
		return classified
	}
	if classified := consultationcqrs.ClassifyError(err); command.IsRejected(classified) {
		return classified
	}
	return err
}

func retryableCommandError(err error) bool {
	if err == nil || command.IsRejected(err) {
		return false
	}
	return cqrspostgres.IsConcurrencyConflict(err)
}

func newCommandBus(innerMiddlewares []command.Middleware) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, innerMiddlewares...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		RetryIf:     retryableCommandError,
		MaxAttempts: 3,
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
