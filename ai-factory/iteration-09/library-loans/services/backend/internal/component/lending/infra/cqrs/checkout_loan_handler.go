package cqrs

import (
	"context"

	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
	"github.com/jackc/pgx/v5"
)

type checkoutLoanHandler struct {
	deps Dependencies
}

func newCheckoutLoanHandler(deps Dependencies) cqrscommand.Handler[publiccommands.CheckOutLoan] {
	return &checkoutLoanHandler{deps: deps}
}

func (h *checkoutLoanHandler) Handle(ctx context.Context, cmd publiccommands.CheckOutLoan) error {
	domainCmd := &domain.CheckOutLoan{
		LoanID:       cmd.LoanID,
		CopyID:       cmd.CopyID,
		PatronID:     cmd.PatronID,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        cmd.DueAt,
	}
	cfg := stateConfig(
		h.deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.LoanState] {
			return persistence.NewLoanRepository(tx)
		},
		domain.InitialLoan,
		domain.EvolveLoan,
	)
	cfg.Precheck = func(ctx context.Context, tx pgx.Tx, _ string) error {
		prereq, err := persistence.LoadCheckoutPrerequisites(ctx, tx, domainCmd.CopyID, domainCmd.PatronID)
		if err != nil {
			return err
		}
		domainCmd.PatronExists = prereq.PatronExists
		domainCmd.PatronSuspended = prereq.PatronSuspended
		domainCmd.CopyAvailable = prereq.CopyAvailable
		domainCmd.CopyReserved = prereq.CopyReserved
		return nil
	}
	cfg.AfterSave = func(ctx context.Context, tx pgx.Tx, id string, _ []eventsv1.Event) error {
		return persistence.ReserveCopy(ctx, tx, domainCmd.CopyID, id, domainCmd.CheckedOutAt)
	}
	decide := func(state domain.LoanState, _ domain.CheckOutLoan) ([]eventsv1.Event, error) {
		return domain.DecideCheckOutLoan(state, *domainCmd)
	}
	handler, err := cqrspersistence.NewCommandHandler(
		persistence.NewStateAdapter(cfg),
		func(c domain.CheckOutLoan) string { return c.LoanID },
		decide,
	)
	if err != nil {
		return err
	}
	return translatePersistenceError(handler.Handle(ctx, *domainCmd))
}
