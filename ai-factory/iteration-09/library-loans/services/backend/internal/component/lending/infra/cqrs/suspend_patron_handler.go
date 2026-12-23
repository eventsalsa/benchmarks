package cqrs

import (
	"context"

	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
)

type suspendPatronHandler struct {
	deps Dependencies
}

func newSuspendPatronHandler(deps Dependencies) cqrscommand.Handler[domain.SuspendPatron] {
	return &suspendPatronHandler{deps: deps}
}

func (h *suspendPatronHandler) Handle(ctx context.Context, cmd domain.SuspendPatron) error {
	domainCmd := cmd
	cfg := patronStateConfig(h.deps)
	cfg.Precheck = func(ctx context.Context, tx pgx.Tx, _ string) error {
		count, err := persistence.CountPatronLateFees(ctx, tx, domainCmd.PatronID, domainCmd.SuspendedAt)
		if err != nil {
			return err
		}
		domainCmd.LateFeeCount = count
		return nil
	}
	decide := func(state domain.PatronState, _ domain.SuspendPatron) ([]eventsv1.Event, error) {
		return domain.DecideSuspendPatron(state, domainCmd)
	}
	handler, err := cqrspersistence.NewCommandHandler(
		persistence.NewStateAdapter(cfg),
		func(c domain.SuspendPatron) string { return c.PatronID },
		decide,
	)
	if err != nil {
		return err
	}
	return translatePersistenceError(handler.Handle(ctx, domainCmd))
}
