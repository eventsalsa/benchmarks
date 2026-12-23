package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"

	"example.com/treasury-ledger/internal/component/ledger/domain"
	commands "example.com/treasury-ledger/internal/component/ledger/public/commands/v1"
)

// PostSettlementHandler adapts the public ledger command to the domain handler.
type PostSettlementHandler struct {
	domain command.Handler[domain.PostSettlement]
}

// Handle implements command.Handler.
func (h *PostSettlementHandler) Handle(ctx context.Context, cmd commands.PostSettlement) error {
	err := h.domain.Handle(ctx, domain.PostSettlement{
		TransferID:      cmd.TransferID,
		DebitAccountID:  cmd.DebitAccountID,
		CreditAccountID: cmd.CreditAccountID,
		AmountMinor:     cmd.AmountMinor,
		Currency:        cmd.Currency,
		SettledAt:       cmd.SettledAt,
		PostedAt:        cmd.PostedAt,
	})
	return MapError(err)
}
