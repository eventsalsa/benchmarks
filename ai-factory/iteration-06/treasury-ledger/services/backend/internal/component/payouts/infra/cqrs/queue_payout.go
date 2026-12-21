package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

func (h *Handlers) registerQueuePayout(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Payout, any, *commands.QueuePayout](
		h.adapter,
		func(cmd *commands.QueuePayout) string { return streamID(cmd.GetPayoutId()) },
		func(state domain.Payout, cmd *commands.QueuePayout) ([]any, error) {
			return domain.DecideQueuePayout(state, domain.QueuePayout{
				PayoutID:    cmd.GetPayoutId(),
				ExpenseID:   cmd.GetExpenseId(),
				EmployeeID:  cmd.GetEmployeeId(),
				AmountCents: cmd.GetAmountCents(),
				Currency:    cmd.GetCurrency(),
				CostCenter:  cmd.GetCostCenter(),
				QueuedAt:    h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
