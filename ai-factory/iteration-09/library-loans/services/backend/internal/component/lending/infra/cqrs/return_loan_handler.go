package cqrs

import (
	"context"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
	"github.com/jackc/pgx/v5"
)

func returnLoanHandler(deps Dependencies) commandHandler[publiccommands.ReturnLoan] {
	cfg := stateConfig(
		deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.LoanState] {
			return persistence.NewLoanRepository(tx)
		},
		domain.InitialLoan,
		domain.EvolveLoan,
	)
	cfg.AfterSave = func(ctx context.Context, tx pgx.Tx, id string, events []eventsv1.Event) error {
		if err := persistence.ReleaseReservation(ctx, tx, id); err != nil {
			return err
		}
		for _, event := range events {
			if returned, ok := event.(eventsv1.LoanReturned); ok {
				return persistence.EnsureCopyOnLoan(ctx, tx, returned.CopyID, returned.LoanID)
			}
		}
		return nil
	}
	return newHandler(cfg, func(cmd publiccommands.ReturnLoan) string { return cmd.LoanID }, func(state domain.LoanState, cmd publiccommands.ReturnLoan) ([]eventsv1.Event, error) {
		return domain.DecideReturnLoan(state, domain.ReturnLoan{
			LoanID:     cmd.LoanID,
			ReturnedAt: cmd.ReturnedAt,
			Condition:  cmd.Condition,
		})
	})
}
