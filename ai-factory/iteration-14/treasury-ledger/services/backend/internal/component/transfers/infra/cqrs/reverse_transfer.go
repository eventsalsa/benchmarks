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

// ReverseTransferHandler handles *cmdsv1.ReverseTransfer.
type ReverseTransferHandler struct {
	inner command.Handler[domain.ReverseTransfer]
}

// NewReverseTransferHandler constructs a ReverseTransferHandler.
func NewReverseTransferHandler(rt *TransferRuntime) (*ReverseTransferHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.ReverseTransfer) string { return cmd.TransferID },
		domain.DecideReverseTransfer,
	)
	if err != nil {
		return nil, err
	}
	return &ReverseTransferHandler{inner: inner}, nil
}

// Handle executes ReverseTransfer through the snapshot-backed adapter.
func (h *ReverseTransferHandler) Handle(ctx context.Context, pb *cmdsv1.ReverseTransfer) error {
	if pb == nil {
		return domain.ErrInvalidReversalRequest
	}
	reversedAt, ok := timestamps.ToTime(pb.GetReversedAt())
	if !ok {
		reversedAt = time.Now().UTC()
	}
	return h.inner.Handle(ctx, domain.ReverseTransfer{
		TransferID: strings.TrimSpace(pb.GetTransferId()),
		ReversedBy: strings.TrimSpace(pb.GetReversedBy()),
		Reason:     strings.TrimSpace(pb.GetReason()),
		ReversedAt: reversedAt,
	})
}
