package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// DecideApproveTransfer enforces dual-control approval rules on pending_approval transfers.
func DecideApproveTransfer(state Transfer, cmd ApproveTransfer) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPendingApproval {
		return nil, ErrTransferNotPendingApproval
	}

	approvedBy := strings.TrimSpace(cmd.ApprovedBy)
	if approvedBy == "" || cmd.ApprovedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	if approvedBy == state.InitiatedBy {
		return nil, ErrSelfApprovalForbidden
	}

	return []any{
		eventsv1.TransferApproved{
			TransferID: state.ID,
			ApprovedBy: approvedBy,
			Reason:     strings.TrimSpace(cmd.Reason),
			ApprovedAt: cmd.ApprovedAt.UTC(),
		},
	}, nil
}

// DecideRejectTransfer enforces dual-control rejection rules on pending_approval transfers.
func DecideRejectTransfer(state Transfer, cmd RejectTransfer) ([]any, error) {
	if state.Status == "" {
		return nil, ErrTransferNotFound
	}
	if state.Status != StatusPendingApproval {
		return nil, ErrTransferNotPendingApproval
	}

	rejectedBy := strings.TrimSpace(cmd.RejectedBy)
	if rejectedBy == "" || cmd.RejectedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}
	if rejectedBy == state.InitiatedBy {
		return nil, ErrSelfApprovalForbidden
	}

	return []any{
		eventsv1.TransferRejected{
			TransferID: state.ID,
			RejectedBy: rejectedBy,
			Reason:     strings.TrimSpace(cmd.Reason),
			RejectedAt: cmd.RejectedAt.UTC(),
		},
	}, nil
}
