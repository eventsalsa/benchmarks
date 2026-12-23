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

type markCopyOnLoanHandler struct {
	deps Dependencies
}

func newMarkCopyOnLoanHandler(deps Dependencies) cqrscommand.Handler[domain.MarkCopyOnLoan] {
	return &markCopyOnLoanHandler{deps: deps}
}

func (h *markCopyOnLoanHandler) Handle(ctx context.Context, cmd domain.MarkCopyOnLoan) error {
	domainCmd := cmd
	cfg := copyStateConfig(h.deps)
	cfg.Precheck = func(ctx context.Context, tx pgx.Tx, _ string) error {
		returned, err := persistence.LoadLoanReturnedForCopyPolicy(ctx, tx, domainCmd.LoanID)
		if err != nil {
			return err
		}
		domainCmd.LoanReturned = returned
		return nil
	}
	decide := func(state domain.CopyState, _ domain.MarkCopyOnLoan) ([]eventsv1.Event, error) {
		return domain.DecideMarkCopyOnLoan(state, domainCmd)
	}
	handler, err := cqrspersistence.NewCommandHandler(
		persistence.NewStateAdapter(cfg),
		func(c domain.MarkCopyOnLoan) string { return c.CopyID },
		decide,
	)
	if err != nil {
		return err
	}
	return translatePersistenceError(handler.Handle(ctx, domainCmd))
}
