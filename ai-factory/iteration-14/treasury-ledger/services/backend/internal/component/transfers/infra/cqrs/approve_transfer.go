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

// ApproveTransferHandler handles *cmdsv1.ApproveTransfer.
type ApproveTransferHandler struct {
	inner command.Handler[domain.ApproveTransfer]
}

// NewApproveTransferHandler constructs an ApproveTransferHandler.
func NewApproveTransferHandler(rt *TransferRuntime) (*ApproveTransferHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.Adapter,
		func(cmd domain.ApproveTransfer) string { return cmd.TransferID },
		domain.DecideApproveTransfer,
	)
	if err != nil {
		return nil, err
	}
	return &ApproveTransferHandler{inner: inner}, nil
}

// Handle executes ApproveTransfer through the snapshot-backed adapter.
func (h *ApproveTransferHandler) Handle(ctx context.Context, pb *cmdsv1.ApproveTransfer) error {
	if pb == nil {
		return domain.ErrInvalidTransferRequest
	}
	approvedAt, ok := timestamps.ToTime(pb.GetApprovedAt())
	if !ok {
		approvedAt = time.Now().UTC()
	}
	return h.inner.Handle(ctx, domain.ApproveTransfer{
		TransferID: strings.TrimSpace(pb.GetTransferId()),
		ApprovedBy: strings.TrimSpace(pb.GetApprovedBy()),
		Reason:     strings.TrimSpace(pb.GetReason()),
		ApprovedAt: approvedAt,
	})
}
