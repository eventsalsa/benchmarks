package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerRetryPayout(bus *command.Bus, adapter cqrsper.Adapter[domain.Payout, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.RetryPayout) string { return targetID(cmd.PayoutID) },
		domain.DecideRetryPayout,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.RetryPayout](func(ctx context.Context, cmd commands.RetryPayout) error {
		return domainHandler.Handle(ctx, domain.RetryPayout{
			PayoutID:    cmd.PayoutID,
			RequestedBy: cmd.RequestedBy,
			RetriedAt:   cmd.RetriedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
