package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/payouts/domain"
)

// RegisterCommands wires payouts command handlers for public and domain commands.
func RegisterCommands(
	bus *command.Bus,
	payoutAdapter cqrsper.Adapter[domain.Payout, any],
	auditAdapter cqrsper.Adapter[domain.PayoutAudit, any],
) error {
	payoutRegistrations := []func(*command.Bus, cqrsper.Adapter[domain.Payout, any]) error{
		registerQueuePayout,
		registerPrepareBankSubmission,
		registerRecordBankSubmissionOutcome,
		registerRecordBankWebhook,
		registerRetryPayout,
	}
	for _, register := range payoutRegistrations {
		if err := register(bus, payoutAdapter); err != nil {
			return err
		}
	}
	return registerRecordPayoutAudit(bus, auditAdapter)
}

// RegisterQueries wires the payouts query handlers.
func RegisterQueries(bus *query.Bus, db cqrspostgres.TxBeginner) error {
	registrations := []func(*query.Bus, cqrspostgres.TxBeginner) error{
		registerGetPayoutLedgerEntry,
		registerListPayoutLedgerEntries,
	}
	for _, register := range registrations {
		if err := register(bus, db); err != nil {
			return err
		}
	}
	return nil
}
