package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

func (h *Handlers) registerRetryPayout(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Payout, any, *commands.RetryPayout](
		h.adapter,
		func(cmd *commands.RetryPayout) string { return streamID(cmd.GetPayoutId()) },
		func(state domain.Payout, cmd *commands.RetryPayout) ([]any, error) {
			return domain.DecideRetryPayout(state, domain.RetryPayout{
				PayoutID: cmd.GetPayoutId(),
				QueuedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
