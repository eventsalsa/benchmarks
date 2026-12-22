package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerRecordBankSubmissionOutcome(bus *command.Bus, adapter cqrsper.Adapter[domain.Payout, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.RecordBankSubmissionOutcome) string { return targetID(cmd.PayoutID) },
		domain.DecideRecordBankSubmissionOutcome,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.RecordBankSubmissionOutcome](func(ctx context.Context, cmd commands.RecordBankSubmissionOutcome) error {
		return domainHandler.Handle(ctx, domain.RecordBankSubmissionOutcome{
			PayoutID:    cmd.PayoutID,
			Succeeded:   cmd.Succeeded,
			ExternalRef: cmd.ExternalRef,
			FailureCode: cmd.FailureCode,
			Reason:      cmd.Reason,
			OccurredAt:  cmd.OccurredAt,
		})
	})
	return command.Register(bus, publicHandler)
}
