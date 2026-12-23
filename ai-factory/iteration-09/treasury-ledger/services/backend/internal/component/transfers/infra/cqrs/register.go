package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
	commands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
)

// RegisterHandlers binds all transfers public command handlers onto the bus.
func RegisterHandlers(bus *command.Bus, stores *transferpersistence.Stores, pool *pgxpool.Pool, keys *encryptionpostgres.Store) error {
	createHandler := &CreateTransferHandler{pool: pool, repo: stores.EventRepo, keys: keys}
	if err := command.Register[commands.CreateTransfer](bus, createHandler); err != nil {
		return err
	}
	domainHandler, err := persistence.NewCommandHandler(
		stores.Adapter,
		func(cmd domain.RecordPaymentProviderWebhook) string { return cmd.TransferID },
		domain.DecideRecordPaymentProviderWebhook,
	)
	if err != nil {
		return err
	}
	return command.Register[commands.RecordPaymentProviderWebhook](bus, &RecordProviderWebhookHandler{domain: domainHandler})
}
