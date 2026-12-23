package bootstrap

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	conscqrs "clinicqueue.dev/backend/internal/component/consultation/infra/cqrs"
	reccqrs "clinicqueue.dev/backend/internal/component/reception/infra/cqrs"
)

type busSet struct {
	receptionCommands    *command.Bus
	receptionQueries     *query.Bus
	consultationCommands *command.Bus
	consultationQueries  *query.Bus
}

func newBuses(cfg Config) (*busSet, error) {
	retryConfig := command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  50 * time.Millisecond,
		RetryIf: func(err error) bool {
			if err == nil || command.IsRejected(err) {
				return false
			}
			return cqrspostgres.IsConcurrencyConflict(err) || errors.Is(err, context.DeadlineExceeded)
		},
	}

	receptionMWs := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	if cfg.Hooks.ReceptionCommandMiddleware != nil {
		receptionMWs = append(receptionMWs, cfg.Hooks.ReceptionCommandMiddleware)
	}
	receptionMWs = append(receptionMWs, command.RetryMiddleware(retryConfig))
	receptionCommands, err := command.NewBus(
		command.WithErrorClassifier(reccqrs.ClassifyError),
		command.WithMiddleware(receptionMWs...),
	)
	if err != nil {
		return nil, err
	}

	consultationMWs := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	if cfg.Hooks.ConsultationCommandMiddleware != nil {
		consultationMWs = append(consultationMWs, cfg.Hooks.ConsultationCommandMiddleware)
	}
	consultationMWs = append(consultationMWs, command.RetryMiddleware(retryConfig))
	consultationCommands, err := command.NewBus(
		command.WithErrorClassifier(conscqrs.ClassifyError),
		command.WithMiddleware(consultationMWs...),
	)
	if err != nil {
		return nil, err
	}

	queryMWs := []query.Middleware{
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	}
	receptionQueries, err := query.NewBus(query.WithMiddleware(queryMWs...))
	if err != nil {
		return nil, err
	}
	consultationQueries, err := query.NewBus(query.WithMiddleware(queryMWs...))
	if err != nil {
		return nil, err
	}

	return &busSet{
		receptionCommands:    receptionCommands,
		receptionQueries:     receptionQueries,
		consultationCommands: consultationCommands,
		consultationQueries:  consultationQueries,
	}, nil
}
