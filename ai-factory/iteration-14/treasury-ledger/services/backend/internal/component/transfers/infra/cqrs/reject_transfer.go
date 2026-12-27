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

// RejectTransferHandler handles *cmdsv1.RejectTransfer.
type RejectTransferHandler struct {
	inner command.Handler[domain.RejectTransfer]
}

// NewRejectTransferHandler constructs a RejectTransferHandler.
func NewRejectTransferHandler(rt *TransferRuntime) (*RejectTransferHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.RejectTransfer) string { return cmd.TransferID },
		domain.DecideRejectTransfer,
	)
	if err != nil {
		return nil, err
	}
	return &RejectTransferHandler{inner: inner}, nil
}

// Handle executes RejectTransfer through the snapshot-backed adapter.
func (h *RejectTransferHandler) Handle(ctx context.Context, pb *cmdsv1.RejectTransfer) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	rejectedAt, ok := timestamps.ToTime(pb.GetRejectedAt())
	if !ok {
		rejectedAt = time.Now().UTC()
	}
	return h.inner.Handle(ctx, domain.RejectTransfer{
		TransferID: strings.TrimSpace(pb.GetTransferId()),
		RejectedBy: strings.TrimSpace(pb.GetRejectedBy()),
		Reason:     strings.TrimSpace(pb.GetReason()),
		RejectedAt: rejectedAt,
	})
}
