package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

// InitiateTransfer dispatches *cmdsv1.InitiateTransfer onto command.Bus.
func (h *Handler) InitiateTransfer(ctx context.Context, req *openapi.InitiateTransferRequest) (openapi.InitiateTransferRes, error) {
	transferID := uuid.New().String()
	if req.TransferID.IsSet() {
		transferID = req.TransferID.Value.String()
	}

	cmd := &cmdsv1.InitiateTransfer{
		TransferId:               transferID,
		SourceAccountId:          req.SourceAccountID.String(),
		DestinationAccountId:     req.DestinationAccountID.String(),
		DestinationAccountNumber: req.DestinationAccountNumber,
		DestinationRoutingNumber: req.DestinationRoutingNumber,
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		IdempotencyKey:           req.IdempotencyKey,
		InitiatedBy:              actorSubject(ctx),
		InitiatedAt:              timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.InitiateTransferBadRequest{Code: "invalid_request", Message: "invalid transfer request"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.InitiateTransferConflict{Code: "conflict", Message: "transfer conflict"}, nil
		default:
			h.logger.Error("initiateTransfer failed", "error", err)
			return &openapi.InitiateTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	parsedID, _ := uuid.Parse(transferID)
	status := "pending_settlement"
	if summary, qErr := query.Execute[*queriesv1.TransferSummary](ctx, h.queryBus, &queriesv1.GetTransfer{
		TransferId: transferID,
	}); qErr == nil && summary.GetStatus() != "" {
		status = summary.GetStatus()
	}
	return &openapi.TransferAcceptedResponse{TransferID: parsedID, Status: status}, nil
}

// ApproveTransfer dispatches *cmdsv1.ApproveTransfer onto command.Bus.
func (h *Handler) ApproveTransfer(ctx context.Context, req openapi.OptApproveTransferRequest, params openapi.ApproveTransferParams) (openapi.ApproveTransferRes, error) {
	reason := ""
	if req.IsSet() {
		reason = req.Value.Reason.Or("")
	}
	cmd := &cmdsv1.ApproveTransfer{
		TransferId: params.TransferId.String(),
		ApprovedBy: actorSubject(ctx),
		Reason:     reason,
		ApprovedAt: timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.ApproveTransferBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.ApproveTransferNotFound{Code: "not_found", Message: "transfer not found"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.ApproveTransferConflict{Code: "conflict", Message: "transfer conflict"}, nil
		default:
			h.logger.Error("approveTransfer failed", "error", err)
			return &openapi.ApproveTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferId, Status: "pending_settlement"}, nil
}

// RejectTransfer dispatches *cmdsv1.RejectTransfer onto command.Bus.
func (h *Handler) RejectTransfer(ctx context.Context, req openapi.OptRejectTransferRequest, params openapi.RejectTransferParams) (openapi.RejectTransferRes, error) {
	reason := ""
	if req.IsSet() {
		reason = req.Value.Reason.Or("")
	}
	cmd := &cmdsv1.RejectTransfer{
		TransferId: params.TransferId.String(),
		RejectedBy: actorSubject(ctx),
		Reason:     reason,
		RejectedAt: timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.RejectTransferBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.RejectTransferNotFound{Code: "not_found", Message: "transfer not found"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.RejectTransferConflict{Code: "conflict", Message: "transfer conflict"}, nil
		default:
			h.logger.Error("rejectTransfer failed", "error", err)
			return &openapi.RejectTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferId, Status: "rejected"}, nil
}

// ReverseTransfer dispatches *cmdsv1.ReverseTransfer onto command.Bus.
func (h *Handler) ReverseTransfer(ctx context.Context, req *openapi.ReverseTransferRequest, params openapi.ReverseTransferParams) (openapi.ReverseTransferRes, error) {
	cmd := &cmdsv1.ReverseTransfer{
		TransferId: params.TransferId.String(),
		ReversedBy: actorSubject(ctx),
		Reason:     req.Reason,
		ReversedAt: timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.ReverseTransferBadRequest{Code: "invalid_request", Message: "invalid reversal request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.ReverseTransferNotFound{Code: "not_found", Message: "transfer not found"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.ReverseTransferConflict{Code: "conflict", Message: "transfer conflict"}, nil
		default:
			h.logger.Error("reverseTransfer failed", "error", err)
			return &openapi.ReverseTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	status := "reversal_pending"
	if summary, qErr := query.Execute[*queriesv1.TransferSummary](ctx, h.queryBus, &queriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	}); qErr == nil && summary.GetStatus() != "" {
		status = summary.GetStatus()
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferId, Status: status}, nil
}

// ListTransfers queries *queriesv1.ListTransfers via query.Execute.
func (h *Handler) ListTransfers(ctx context.Context, params openapi.ListTransfersParams) (openapi.ListTransfersRes, error) {
	limit, ok := safeInt32(params.Limit.Or(20))
	if !ok {
		return &openapi.ListTransfersBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	offset, ok := safeInt32(params.Offset.Or(0))
	if !ok {
		return &openapi.ListTransfersBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	q := &queriesv1.ListTransfers{
		Status:   params.Status.Or(""),
		Currency: params.Currency.Or(""),
		Limit:    limit,
		Offset:   offset,
	}
	resp, err := query.Execute[*queriesv1.ListTransfersResponse](ctx, h.queryBus, q)
	if err != nil {
		if errors.Is(err, public.ErrInvalidRequest) {
			return &openapi.ListTransfersBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		}
		h.logger.Error("listTransfers failed", "error", err)
		return &openapi.ListTransfersInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
	}
	items := make([]openapi.TransferSummary, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		items = append(items, toOASTransferSummary(it))
	}
	return &openapi.ListTransfersResponse{Items: items, Total: resp.GetTotal()}, nil
}

// GetTransfer queries *queriesv1.GetTransfer via query.Execute.
func (h *Handler) GetTransfer(ctx context.Context, params openapi.GetTransferParams) (openapi.GetTransferRes, error) {
	resp, err := query.Execute[*queriesv1.TransferSummary](ctx, h.queryBus, &queriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.GetTransferBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.GetTransferNotFound{Code: "not_found", Message: "transfer not found"}, nil
		default:
			h.logger.Error("getTransfer failed", "error", err)
			return &openapi.GetTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	out := toOASTransferSummary(resp)
	return &out, nil
}

// CancelTransfer dispatches *cmdsv1.CancelTransfer onto command.Bus.
func (h *Handler) CancelTransfer(ctx context.Context, req *openapi.CancelTransferRequest, params openapi.CancelTransferParams) (openapi.CancelTransferRes, error) {
	cmd := &cmdsv1.CancelTransfer{
		TransferId:  params.TransferId.String(),
		CancelledBy: actorSubject(ctx),
		Reason:      req.Reason,
		CancelledAt: timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.CancelTransferBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.CancelTransferNotFound{Code: "not_found", Message: "transfer not found"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.CancelTransferConflict{Code: "conflict", Message: "transfer conflict"}, nil
		default:
			h.logger.Error("cancelTransfer failed", "error", err)
			return &openapi.CancelTransferInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferId, Status: "cancelled"}, nil
}

// EraseTransferBankDetails dispatches *cmdsv1.EraseBankDetails onto command.Bus.
func (h *Handler) EraseTransferBankDetails(ctx context.Context, params openapi.EraseTransferBankDetailsParams) (openapi.EraseTransferBankDetailsRes, error) {
	cmd := &cmdsv1.EraseBankDetails{
		TransferId: params.TransferId.String(),
		ErasedBy:   actorSubject(ctx),
		ErasedAt:   timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.EraseTransferBankDetailsBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.EraseTransferBankDetailsNotFound{Code: "not_found", Message: "transfer not found"}, nil
		default:
			h.logger.Error("eraseTransferBankDetails failed", "error", err)
			return &openapi.EraseTransferBankDetailsInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferId, Status: "erased"}, nil
}

func toOASTransferSummary(it *queriesv1.TransferSummary) openapi.TransferSummary {
	tid, _ := uuid.Parse(it.GetTransferId())
	src, _ := uuid.Parse(it.GetSourceAccountId())
	dst, _ := uuid.Parse(it.GetDestinationAccountId())
	out := openapi.TransferSummary{
		TransferID:              tid,
		SourceAccountID:         src,
		DestinationAccountID:    dst,
		DestinationAccountLast4: it.GetDestinationAccountLast4(),
		AmountMinor:             it.GetAmountMinor(),
		Currency:                it.GetCurrency(),
		IdempotencyKey:          it.GetIdempotencyKey(),
		Status:                  it.GetStatus(),
		InitiatedBy:             it.GetInitiatedBy(),
		BankDetailsErased:       it.GetBankDetailsErased(),
		RequiresApproval:        openapi.NewOptBool(it.GetRequiresApproval()),
		Version:                 it.GetVersion(),
		CreatedAt:               it.GetCreatedAt().AsTime().UTC(),
		UpdatedAt:               it.GetUpdatedAt().AsTime().UTC(),
	}
	if it.GetProviderRef() != "" {
		out.ProviderRef = openapi.NewOptString(it.GetProviderRef())
	}
	if it.GetFailureReasonCode() != "" {
		out.FailureReasonCode = openapi.NewOptString(it.GetFailureReasonCode())
	}
	if it.GetJournalEntryId() != "" {
		out.JournalEntryID = openapi.NewOptString(it.GetJournalEntryId())
	}
	if it.GetApprovedBy() != "" {
		out.ApprovedBy = openapi.NewOptString(it.GetApprovedBy())
	}
	if it.GetApprovalReason() != "" {
		out.ApprovalReason = openapi.NewOptString(it.GetApprovalReason())
	}
	if it.GetApprovedAt() != nil {
		out.ApprovedAt = openapi.NewOptDateTime(it.GetApprovedAt().AsTime().UTC())
	}
	if it.GetRejectedBy() != "" {
		out.RejectedBy = openapi.NewOptString(it.GetRejectedBy())
	}
	if it.GetRejectionReason() != "" {
		out.RejectionReason = openapi.NewOptString(it.GetRejectionReason())
	}
	if it.GetRejectedAt() != nil {
		out.RejectedAt = openapi.NewOptDateTime(it.GetRejectedAt().AsTime().UTC())
	}
	if it.GetReversedBy() != "" {
		out.ReversedBy = openapi.NewOptString(it.GetReversedBy())
	}
	if it.GetReversalReason() != "" {
		out.ReversalReason = openapi.NewOptString(it.GetReversalReason())
	}
	if it.GetReversedAt() != nil {
		out.ReversedAt = openapi.NewOptDateTime(it.GetReversedAt().AsTime().UTC())
	}
	if it.GetReversalJournalEntryId() != "" {
		out.ReversalJournalEntryID = openapi.NewOptString(it.GetReversalJournalEntryId())
	}
	return out
}
