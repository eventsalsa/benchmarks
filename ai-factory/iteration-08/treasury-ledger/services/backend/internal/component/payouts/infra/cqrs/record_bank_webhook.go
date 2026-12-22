package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerRecordBankWebhook(bus *command.Bus, adapter cqrsper.Adapter[domain.Payout, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.RecordBankWebhook) string { return targetID(cmd.PayoutID) },
		domain.DecideRecordBankWebhook,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.RecordBankWebhook](func(ctx context.Context, cmd commands.RecordBankWebhook) error {
		return domainHandler.Handle(ctx, domain.RecordBankWebhook{
			PayoutID:    cmd.PayoutID,
			ExternalRef: cmd.ExternalRef,
			Status:      cmd.Status,
			FailureCode: cmd.FailureCode,
			Reason:      cmd.Reason,
			OccurredAt:  cmd.OccurredAt,
		})
	})
	return command.Register(bus, publicHandler)
}
