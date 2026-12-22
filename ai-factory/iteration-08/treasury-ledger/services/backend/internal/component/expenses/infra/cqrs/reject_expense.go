package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/expenses/domain"
	"treasury-ledger/backend/internal/component/expenses/public/commands"
)

func registerRejectExpense(bus *command.Bus, adapter cqrsper.Adapter[domain.Expense, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.RejectExpense) string { return targetID(cmd.ExpenseID) },
		domain.DecideRejectExpense,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.RejectExpense](func(ctx context.Context, cmd commands.RejectExpense) error {
		return domainHandler.Handle(ctx, domain.RejectExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			Reason:     cmd.Reason,
			RejectedAt: cmd.RejectedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
