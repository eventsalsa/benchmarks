package cqrs

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	commandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
)

type cmdFunc[C any] func(ctx context.Context, cmd C) error

func (f cmdFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

func tsOrNow(ts *timestamppb.Timestamp) time.Time {
	if ts != nil && ts.IsValid() {
		return ts.AsTime().UTC()
	}
	return time.Now().UTC()
}

// RegisterCommandHandlers registers public OpenAccount and internal policy-only
// PostTransferEntry handlers on bus.
func RegisterCommandHandlers(
	bus *command.Bus,
	accountAdapter persistence.Adapter[domain.Account, any],
	entryAdapter persistence.Adapter[domain.JournalEntry, any],
) error {
	openInner, err := persistence.NewCommandHandler(
		accountAdapter,
		func(cmd domain.OpenAccount) string { return cmd.AccountID },
		domain.DecideOpenAccount,
	)
	if err != nil {
		return fmt.Errorf("create open account handler: %w", err)
	}
	if err := command.Register(bus, cmdFunc[*commandsv1.OpenAccount](func(ctx context.Context, cmd *commandsv1.OpenAccount) error {
		return openInner.Handle(ctx, domain.OpenAccount{
			AccountID:     cmd.GetAccountId(),
			OwnerName:     cmd.GetOwnerName(),
			Currency:      cmd.GetCurrency(),
			AccountNumber: cmd.GetAccountNumber(),
			RoutingNumber: cmd.GetRoutingNumber(),
			OpenedAt:      tsOrNow(cmd.GetOpenedAt()),
		})
	})); err != nil {
		return fmt.Errorf("register OpenAccount: %w", err)
	}

	postInner, err := persistence.NewCommandHandler(
		entryAdapter,
		func(cmd domain.PostTransferEntry) string { return cmd.EntryID },
		domain.DecidePostTransferEntry,
	)
	if err != nil {
		return fmt.Errorf("create post entry handler: %w", err)
	}
	if err := command.Register(bus, postInner); err != nil {
		return fmt.Errorf("register PostTransferEntry: %w", err)
	}

	return nil
}
