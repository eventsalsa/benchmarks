package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"example.com/treasury-ledger/internal/component/ledger/domain"
	ledgerpersistence "example.com/treasury-ledger/internal/component/ledger/infra/persistence"
	commands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
)

// RegisterHandlers binds ledger public command handlers onto the command bus.
func RegisterHandlers(bus *command.Bus, stores *ledgerpersistence.Stores) error {
	domainHandler, err := persistence.NewCommandHandler(
		stores.Adapter,
		func(cmd domain.PostSettlement) string { return cmd.TransferID },
		domain.DecidePostSettlement,
	)
	if err != nil {
		return err
	}
	return command.Register[commands.PostSettlement](bus, &PostSettlementHandler{domain: domainHandler})
}
