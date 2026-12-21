package bootstrap

import (
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	consultationpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
	receptionpublic "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
)

func newCommandBus(options Options) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, options.commandMiddlewares...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  100 * time.Millisecond,
		RetryIf:     shouldRetryCommand,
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
	if command.IsRejected(err) {
		return err
	}
	if isBusinessError(err) {
		return command.Reject(err)
	}
	return err
}

func shouldRetryCommand(err error) bool {
	if err == nil || command.IsRejected(err) || cqrspostgres.IsConcurrencyConflict(err) {
		return false
	}
	return !isBusinessError(err)
}

func isBusinessError(err error) bool {
	return errors.Is(err, receptionpublic.ErrInvalidRequest) ||
		errors.Is(err, receptionpublic.ErrPatientValidation) ||
		errors.Is(err, receptionpublic.ErrPatientNotFound) ||
		errors.Is(err, receptionpublic.ErrPatientAlreadyRegistered) ||
		errors.Is(err, receptionpublic.ErrPhoneAlreadyInUse) ||
		errors.Is(err, receptionpublic.ErrPatientErased) ||
		errors.Is(err, receptionpublic.ErrQueueEntryValidation) ||
		errors.Is(err, receptionpublic.ErrQueueEntryNotFound) ||
		errors.Is(err, receptionpublic.ErrQueueEntryConflict) ||
		errors.Is(err, receptionpublic.ErrKioskTokenValidation) ||
		errors.Is(err, receptionpublic.ErrKioskTokenNotFound) ||
		errors.Is(err, receptionpublic.ErrKioskTokenExists) ||
		errors.Is(err, receptionpublic.ErrConcurrencyConflict) ||
		errors.Is(err, consultationpublic.ErrInvalidRequest) ||
		errors.Is(err, consultationpublic.ErrConsultationNotFound) ||
		errors.Is(err, consultationpublic.ErrConsultationConflict) ||
		errors.Is(err, consultationpublic.ErrPatientNotFound) ||
		errors.Is(err, consultationpublic.ErrPatientErased) ||
		errors.Is(err, consultationpublic.ErrConsultationRedacted) ||
		errors.Is(err, consultationpublic.ErrFollowUpNotFound) ||
		errors.Is(err, consultationpublic.ErrFollowUpConflict) ||
		errors.Is(err, consultationpublic.ErrConcurrencyConflict)
}
