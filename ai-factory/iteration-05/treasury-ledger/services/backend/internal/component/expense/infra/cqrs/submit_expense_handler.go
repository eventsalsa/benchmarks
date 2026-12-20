package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
)

func NewSubmitExpenseHandler(adapter persistence.Adapter[domain.State, any]) command.Handler[expensecommands.SubmitExpenseV1] {
	inner := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.SubmitExpense) string { return cmd.ExpenseID },
		domain.DecideSubmitExpense,
	)
	return command.Func[expensecommands.SubmitExpenseV1](func(ctx context.Context, cmd expensecommands.SubmitExpenseV1) error {
		return inner.Handle(ctx, domain.SubmitExpense{
			ExpenseID:   cmd.ExpenseID,
			EmployeeID:  cmd.EmployeeID,
			Currency:    cmd.Currency,
			TotalCents:  cmd.TotalCents,
			Description: cmd.Description,
		})
	})
}
