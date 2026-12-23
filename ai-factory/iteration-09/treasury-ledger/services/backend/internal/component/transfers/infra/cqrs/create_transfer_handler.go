package cqrs

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/treasury-ledger/internal/component/transfers/domain"
	transferpersistence "example.com/treasury-ledger/internal/component/transfers/infra/persistence"
	commands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
)

// CreateTransferHandler creates transfers and their encryption keys atomically.
type CreateTransferHandler struct {
	pool *pgxpool.Pool
	repo *cqrspostgres.EventRepository[any]
	keys *encryptionpostgres.Store
}

// Handle implements command.Handler.
func (h *CreateTransferHandler) Handle(ctx context.Context, cmd commands.CreateTransfer) error {
	var mapped error
	err := cqrspostgres.InTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		history, version, err := h.repo.LoadTx(ctx, tx, cmd.TransferID)
		if err != nil {
			return err
		}
		state := domain.InitialTransfer(cmd.TransferID)
		for _, event := range history {
			state = domain.EvolveTransfer(state, event)
		}
		events, err := domain.DecideCreateTransfer(state, domain.CreateTransfer{
			TransferID:               cmd.TransferID,
			CustomerID:               cmd.CustomerID,
			AmountMinor:              cmd.AmountMinor,
			Currency:                 cmd.Currency,
			SourceAccountHolder:      cmd.SourceAccountHolder,
			SourceAccountNumber:      cmd.SourceAccountNumber,
			SourceBankCode:           cmd.SourceBankCode,
			DestinationAccountHolder: cmd.DestinationAccountHolder,
			DestinationAccountNumber: cmd.DestinationAccountNumber,
			DestinationBankCode:      cmd.DestinationBankCode,
			CreatedAt:                cmd.CreatedAt,
		})
		if err != nil {
			mapped = MapError(err)
			return mapped
		}
		if len(events) == 0 {
			return nil
		}
		if version == 0 {
			if _, err := h.keys.CreateKey(ctx, tx, transferpersistence.EncryptionScope, cmd.TransferID); err != nil {
				return err
			}
		}
		return h.repo.AppendTx(ctx, tx, cmd.TransferID, version, events)
	})
	if err != nil {
		if mapped != nil {
			return mapped
		}
		return MapError(err)
	}
	return nil
}
