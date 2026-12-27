package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
)

// ConfirmTransferReversalHandler handles the internal policy-only domain.ConfirmTransferReversal command.
type ConfirmTransferReversalHandler struct {
	inner command.Handler[domain.ConfirmTransferReversal]
}

// NewConfirmTransferReversalHandler constructs a ConfirmTransferReversalHandler.
func NewConfirmTransferReversalHandler(rt *TransferRuntime) (*ConfirmTransferReversalHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.ConfirmTransferReversal) string { return cmd.TransferID },
		domain.DecideConfirmTransferReversal,
	)
	if err != nil {
		return nil, err
	}
	return &ConfirmTransferReversalHandler{inner: inner}, nil
}

// Handle executes ConfirmTransferReversal through the snapshot-backed adapter.
func (h *ConfirmTransferReversalHandler) Handle(ctx context.Context, cmd domain.ConfirmTransferReversal) error {
	return h.inner.Handle(ctx, cmd)
}
