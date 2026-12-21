package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
)

func (h *Handlers) registerApproveExpense(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Expense, any, *commands.ApproveExpense](
		h.adapter,
		func(cmd *commands.ApproveExpense) string { return streamID(cmd.GetExpenseId()) },
		func(state domain.Expense, cmd *commands.ApproveExpense) ([]any, error) {
			return domain.DecideApproveExpense(state, domain.ApproveExpense{
				ExpenseID:  cmd.GetExpenseId(),
				ApproverID: cmd.GetApproverId(),
				CostCenter: cmd.GetCostCenter(),
				ApprovedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
