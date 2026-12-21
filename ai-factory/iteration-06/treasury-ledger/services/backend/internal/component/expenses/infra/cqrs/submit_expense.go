package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
)

func (h *Handlers) registerSubmitExpense(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Expense, any, *commands.SubmitExpense](
		h.adapter,
		func(cmd *commands.SubmitExpense) string { return streamID(cmd.GetExpenseId()) },
		func(state domain.Expense, cmd *commands.SubmitExpense) ([]any, error) {
			return domain.DecideSubmitExpense(state, domain.SubmitExpense{
				ExpenseID:   cmd.GetExpenseId(),
				EmployeeID:  cmd.GetEmployeeId(),
				AmountCents: cmd.GetAmountCents(),
				Currency:    cmd.GetCurrency(),
				Description: cmd.GetDescription(),
				SubmittedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
