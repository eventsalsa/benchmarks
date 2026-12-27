package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
)

// ConfirmLedgerPostingHandler handles the internal policy-only domain.ConfirmLedgerPosting command.
type ConfirmLedgerPostingHandler struct {
	inner command.Handler[domain.ConfirmLedgerPosting]
}

// NewConfirmLedgerPostingHandler constructs a ConfirmLedgerPostingHandler.
func NewConfirmLedgerPostingHandler(rt *TransferRuntime) (*ConfirmLedgerPostingHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.ConfirmLedgerPosting) string { return cmd.TransferID },
		domain.DecideConfirmLedgerPosting,
	)
	if err != nil {
		return nil, err
	}
	return &ConfirmLedgerPostingHandler{inner: inner}, nil
}

// Handle executes ConfirmLedgerPosting through the snapshot-backed adapter.
func (h *ConfirmLedgerPostingHandler) Handle(ctx context.Context, cmd domain.ConfirmLedgerPosting) error {
	return h.inner.Handle(ctx, cmd)
}
