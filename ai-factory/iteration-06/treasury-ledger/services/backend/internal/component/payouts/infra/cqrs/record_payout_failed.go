package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

func (h *Handlers) registerRecordPayoutFailed(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Payout, any, *commands.RecordPayoutFailed](
		h.adapter,
		func(cmd *commands.RecordPayoutFailed) string { return streamID(cmd.GetPayoutId()) },
		func(state domain.Payout, cmd *commands.RecordPayoutFailed) ([]any, error) {
			return domain.DecideRecordPayoutFailed(state, domain.RecordPayoutFailed{
				PayoutID: cmd.GetPayoutId(),
				Reason:   cmd.GetReason(),
				FailedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
