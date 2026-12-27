package cqrs

import (
	"context"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// CancelTransferHandler handles *cmdsv1.CancelTransfer.
type CancelTransferHandler struct {
	inner command.Handler[domain.CancelTransfer]
}

// NewCancelTransferHandler constructs a CancelTransferHandler.
func NewCancelTransferHandler(rt *TransferRuntime) (*CancelTransferHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.CancelTransfer) string { return cmd.TransferID },
		domain.DecideCancelTransfer,
	)
	if err != nil {
		return nil, err
	}
	return &CancelTransferHandler{inner: inner}, nil
}

// Handle executes CancelTransfer through the snapshot-backed adapter.
func (h *CancelTransferHandler) Handle(ctx context.Context, pb *cmdsv1.CancelTransfer) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	cancelledAt, ok := timestamps.ToTime(pb.GetCancelledAt())
	if !ok {
		cancelledAt = time.Now().UTC()
	}
	cmd := domain.CancelTransfer{
		TransferID:  strings.TrimSpace(pb.GetTransferId()),
		CancelledBy: strings.TrimSpace(pb.GetCancelledBy()),
		Reason:      strings.TrimSpace(pb.GetReason()),
		CancelledAt: cancelledAt,
	}
	return h.inner.Handle(ctx, cmd)
}
