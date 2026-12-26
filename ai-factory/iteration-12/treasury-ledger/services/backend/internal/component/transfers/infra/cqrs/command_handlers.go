package cqrs

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	commandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
)

type cmdFunc[C any] func(ctx context.Context, cmd C) error

func (f cmdFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}

// RegisterCommandHandlers registers all public transfers command handlers on bus.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Transfer, any]) error {
	initInner, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.InitiateTransfer) string { return cmd.TransferID },
		domain.DecideInitiate,
	)
	if err != nil {
		return fmt.Errorf("create initiate handler: %w", err)
	}
	if err := command.Register(bus, cmdFunc[*commandsv1.InitiateTransfer](func(ctx context.Context, cmd *commandsv1.InitiateTransfer) error {
		return initInner.Handle(ctx, domain.InitiateTransfer{
			TransferID:           cmd.GetTransferId(),
			SourceAccountID:      cmd.GetSourceAccountId(),
			DestinationAccountID: cmd.GetDestinationAccountId(),
			AmountCents:          cmd.GetAmountCents(),
			Currency:             cmd.GetCurrency(),
			AccountNumber:        cmd.GetAccountNumber(),
			RoutingNumber:        cmd.GetRoutingNumber(),
			ExternalReference:    cmd.GetExternalReference(),
			InitiatedAt:          tsOrNow(cmd.GetInitiatedAt()),
		})
	})); err != nil {
		return fmt.Errorf("register InitiateTransfer: %w", err)
	}

	settleInner, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RecordSettlement) string { return cmd.TransferID },
		domain.DecideRecordSettlement,
	)
	if err != nil {
		return fmt.Errorf("create settle handler: %w", err)
	}
	if err := command.Register(bus, cmdFunc[*commandsv1.RecordSettlement](func(ctx context.Context, cmd *commandsv1.RecordSettlement) error {
		return settleInner.Handle(ctx, domain.RecordSettlement{
			TransferID:      cmd.GetTransferId(),
			ProviderEventID: cmd.GetProviderEventId(),
			SettledAt:       tsOrNow(cmd.GetSettledAt()),
		})
	})); err != nil {
		return fmt.Errorf("register RecordSettlement: %w", err)
	}

	failInner, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RecordTransferFailure) string { return cmd.TransferID },
		domain.DecideRecordFailure,
	)
	if err != nil {
		return fmt.Errorf("create fail handler: %w", err)
	}
	if err := command.Register(bus, cmdFunc[*commandsv1.RecordTransferFailure](func(ctx context.Context, cmd *commandsv1.RecordTransferFailure) error {
		return failInner.Handle(ctx, domain.RecordTransferFailure{
			TransferID:      cmd.GetTransferId(),
			ProviderEventID: cmd.GetProviderEventId(),
			Reason:          cmd.GetReason(),
			FailedAt:        tsOrNow(cmd.GetFailedAt()),
		})
	})); err != nil {
		return fmt.Errorf("register RecordTransferFailure: %w", err)
	}

	return nil
}
