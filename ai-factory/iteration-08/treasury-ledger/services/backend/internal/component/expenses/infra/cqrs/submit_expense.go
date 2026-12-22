package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/expenses/domain"
	"treasury-ledger/backend/internal/component/expenses/public/commands"
)

func registerSubmitExpense(bus *command.Bus, adapter cqrsper.Adapter[domain.Expense, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.SubmitExpense) string { return targetID(cmd.ExpenseID) },
		domain.DecideSubmitExpense,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.SubmitExpense](func(ctx context.Context, cmd commands.SubmitExpense) error {
		return domainHandler.Handle(ctx, domain.SubmitExpense{
			ExpenseID:   cmd.ExpenseID,
			SubmitterID: cmd.SubmitterID,
			AmountCents: cmd.AmountCents,
			Description: cmd.Description,
			SubmittedAt: cmd.SubmittedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
