package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerPrepareBankSubmission(bus *command.Bus, adapter cqrsper.Adapter[domain.Payout, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.PrepareBankSubmission) string { return targetID(cmd.PayoutID) },
		domain.DecidePrepareBankSubmission,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.PrepareBankSubmission](func(ctx context.Context, cmd commands.PrepareBankSubmission) error {
		return domainHandler.Handle(ctx, domain.PrepareBankSubmission{
			PayoutID:   cmd.PayoutID,
			PreparedAt: cmd.PreparedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
