package bootstrap

import (
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "library-loans/internal/lending/infra/cqrs"
)

func NewBuses(extraCmdMW ...command.Middleware) (*command.Bus, *query.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, nil, fmt.Errorf("command observability middleware: %w", err)
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 15 * time.Millisecond,
		MaxBackoff:  150 * time.Millisecond,
		RetryIf: func(err error) bool {
			return errors.Is(err, persistence.ErrConcurrencyConflict)
		},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("command retry middleware: %w", err)
	}
	cmdMWs := []command.Middleware{
		obsMW,
		command.DisallowNestedCommandMiddleware(),
	}
	cmdMWs = append(cmdMWs, extraCmdMW...)
	cmdMWs = append(cmdMWs, retryMW)

	cmdBus, err := command.NewBus(
		command.WithErrorClassifier(lendingcqrs.ClassifyError),
		command.WithMiddleware(cmdMWs...),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create command bus: %w", err)
	}

	qObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, nil, fmt.Errorf("query observability middleware: %w", err)
	}
	queryBus, err := query.NewBus(
		query.WithMiddleware(qObsMW, query.DisallowInCommandMiddleware()),
	)
	if err != nil {
		return nil, nil, fmt.Errorf("create query bus: %w", err)
	}
	return cmdBus, queryBus, nil
}
