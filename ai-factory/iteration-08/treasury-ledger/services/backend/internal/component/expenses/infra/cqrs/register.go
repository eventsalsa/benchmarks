package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/expenses/domain"
)

// RegisterCommands wires the expenses command handlers for both public and domain commands.
func RegisterCommands(bus *command.Bus, adapter cqrsper.Adapter[domain.Expense, any]) error {
	registrations := []func(*command.Bus, cqrsper.Adapter[domain.Expense, any]) error{
		registerSubmitExpense,
		registerAttachReceipt,
		registerApproveExpense,
		registerRejectExpense,
	}
	for _, register := range registrations {
		if err := register(bus, adapter); err != nil {
			return err
		}
	}
	return nil
}

// RegisterQueries wires the expenses query handlers.
func RegisterQueries(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	registrations := []func(*query.Bus, cqrspostgres.TxBeginner) error{
		registerGetExpenseSummary,
		registerListExpenseSummaries,
	}
	for _, register := range registrations {
		if err := register(bus, db); err != nil {
			return err
		}
	}
	return nil
}
