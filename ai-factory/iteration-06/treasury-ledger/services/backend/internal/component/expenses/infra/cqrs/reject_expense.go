package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
)

func (h *Handlers) registerRejectExpense(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Expense, any, *commands.RejectExpense](
		h.adapter,
		func(cmd *commands.RejectExpense) string { return streamID(cmd.GetExpenseId()) },
		func(state domain.Expense, cmd *commands.RejectExpense) ([]any, error) {
			return domain.DecideRejectExpense(state, domain.RejectExpense{
				ExpenseID:  cmd.GetExpenseId(),
				ApproverID: cmd.GetApproverId(),
				Reason:     cmd.GetReason(),
				RejectedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
