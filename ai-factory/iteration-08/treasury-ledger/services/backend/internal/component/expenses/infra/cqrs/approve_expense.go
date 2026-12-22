package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/expenses/domain"
	"treasury-ledger/backend/internal/component/expenses/public/commands"
)

func registerApproveExpense(bus *command.Bus, adapter cqrsper.Adapter[domain.Expense, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.ApproveExpense) string { return targetID(cmd.ExpenseID) },
		domain.DecideApproveExpense,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.ApproveExpense](func(ctx context.Context, cmd commands.ApproveExpense) error {
		return domainHandler.Handle(ctx, domain.ApproveExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			ApprovedAt: cmd.ApprovedAt,
			Currency:   cmd.Currency,
			CostCenter: cmd.CostCenter,
		})
	})
	return command.Register(bus, publicHandler)
}
