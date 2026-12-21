package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

func (h *Handlers) registerRecordPayoutExecuted(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Payout, any, *commands.RecordPayoutExecuted](
		h.adapter,
		func(cmd *commands.RecordPayoutExecuted) string { return streamID(cmd.GetPayoutId()) },
		func(state domain.Payout, cmd *commands.RecordPayoutExecuted) ([]any, error) {
			return domain.DecideRecordPayoutExecuted(state, domain.RecordPayoutExecuted{
				PayoutID:   cmd.GetPayoutId(),
				GatewayRef: cmd.GetGatewayRef(),
				ExecutedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
