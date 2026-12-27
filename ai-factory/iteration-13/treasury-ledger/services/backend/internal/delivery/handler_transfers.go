package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	transferspublic "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

func (h *Handler) CreateTransfer(ctx context.Context, req *gen.CreateTransferRequest) (gen.CreateTransferRes, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		e := gen.CreateTransferUnauthorized(errResp("unauthorized"))
		return &e, nil
	}
	id := uuid.New().String()
	now := time.Now().UTC()
	var ref *string
	if req.Reference.Set {
		r := req.Reference.Value
		ref = &r
	}
	cmd := &transferscommandsv1.CreateTransfer{
		TransferId:               id,
		SourceAccountId:          req.SourceAccountID.String(),
		DestinationAccountId:     req.DestinationAccountID.String(),
		BeneficiaryName:          req.BeneficiaryName,
		BeneficiaryAccountNumber: req.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: req.BeneficiaryRoutingNumber,
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		Reference:                ref,
		IdempotencyKey:           req.IdempotencyKey,
		CreatedBy:                principal.Subject,
		CreatedAt:                timestamppb.New(now),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrDuplicateIdempotencyKey):
			r := gen.CreateTransferConflict(errResp("duplicate idempotency key"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidTransferRequest), command.IsRejected(err):
			r := gen.CreateTransferBadRequest(errResp("invalid transfer request"))
			return &r, nil
		default:
			r := gen.CreateTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}

	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{TransferId: id})
	if err != nil {
		r := gen.CreateTransferInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenTransferSummary(summary), nil
}

func (h *Handler) ApproveTransfer(ctx context.Context, req gen.OptDecisionTransferRequest, params gen.ApproveTransferParams) (gen.ApproveTransferRes, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		e := gen.ApproveTransferUnauthorized(errResp("unauthorized"))
		return &e, nil
	}
	var reason *string
	if req.Set && req.Value.Reason.Set {
		r := req.Value.Reason.Value
		reason = &r
	}
	cmd := &transferscommandsv1.ApproveTransfer{
		TransferId: params.TransferId.String(),
		ApprovedBy: principal.Subject,
		Reason:     reason,
		ApprovedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrTransferNotFound):
			r := gen.ApproveTransferNotFound(errResp("transfer not found"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrSelfApprovalForbidden):
			r := gen.ApproveTransferForbidden(errResp("self-approval forbidden"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrTransferNotPendingApproval):
			r := gen.ApproveTransferConflict(errResp("transfer not pending approval"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidTransferRequest), command.IsRejected(err):
			r := gen.ApproveTransferBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.ApproveTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		r := gen.ApproveTransferInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenTransferSummary(summary), nil
}

func (h *Handler) RejectTransfer(ctx context.Context, req gen.OptDecisionTransferRequest, params gen.RejectTransferParams) (gen.RejectTransferRes, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		e := gen.RejectTransferUnauthorized(errResp("unauthorized"))
		return &e, nil
	}
	var reason *string
	if req.Set && req.Value.Reason.Set {
		r := req.Value.Reason.Value
		reason = &r
	}
	cmd := &transferscommandsv1.RejectTransfer{
		TransferId: params.TransferId.String(),
		RejectedBy: principal.Subject,
		Reason:     reason,
		RejectedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrTransferNotFound):
			r := gen.RejectTransferNotFound(errResp("transfer not found"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrSelfApprovalForbidden):
			r := gen.RejectTransferForbidden(errResp("self-approval forbidden"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrTransferNotPendingApproval):
			r := gen.RejectTransferConflict(errResp("transfer not pending approval"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidTransferRequest), command.IsRejected(err):
			r := gen.RejectTransferBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.RejectTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		r := gen.RejectTransferInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenTransferSummary(summary), nil
}

func (h *Handler) ReverseTransfer(ctx context.Context, req *gen.ReverseTransferRequest, params gen.ReverseTransferParams) (gen.ReverseTransferRes, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		e := gen.ReverseTransferUnauthorized(errResp("unauthorized"))
		return &e, nil
	}
	cmd := &transferscommandsv1.ReverseTransfer{
		TransferId: params.TransferId.String(),
		ReversedBy: principal.Subject,
		Reason:     req.Reason,
		ReversedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrTransferNotFound):
			r := gen.ReverseTransferNotFound(errResp("transfer not found"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrTransferNotReversible):
			r := gen.ReverseTransferConflict(errResp("transfer not reversible"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidReversalRequest), command.IsRejected(err):
			r := gen.ReverseTransferBadRequest(errResp("invalid reversal request"))
			return &r, nil
		default:
			r := gen.ReverseTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		r := gen.ReverseTransferInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenTransferSummary(summary), nil
}

func (h *Handler) GetTransfer(ctx context.Context, params gen.GetTransferParams) (gen.GetTransferRes, error) {
	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrTransferNotFound):
			r := gen.GetTransferNotFound(errResp("transfer not found"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidTransferRequest):
			r := gen.GetTransferBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.GetTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	return toGenTransferSummary(summary), nil
}

func (h *Handler) ListTransfers(ctx context.Context, params gen.ListTransfersParams) (gen.ListTransfersRes, error) {
	var limit, offset int32
	if params.Limit.Set {
		limit = clampInt32(params.Limit.Value)
	}
	if params.Offset.Set {
		offset = clampInt32(params.Offset.Value)
	}
	res, err := query.Execute[*transfersqueriesv1.ListTransfersResult](ctx, h.queryBus, &transfersqueriesv1.ListTransfers{
		Status: params.Status.Value,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		r := gen.ListTransfersInternalServerError(errResp("internal error"))
		return &r, nil
	}
	items := make([]gen.TransferSummary, 0, len(res.GetTransfers()))
	for _, s := range res.GetTransfers() {
		items = append(items, *toGenTransferSummary(s))
	}
	return &gen.ListTransfersResponse{
		Transfers: items,
		Total:     res.GetTotal(),
	}, nil
}

func (h *Handler) CancelTransfer(ctx context.Context, req *gen.CancelTransferRequest, params gen.CancelTransferParams) (gen.CancelTransferRes, error) {
	cmd := &transferscommandsv1.CancelTransfer{
		TransferId:  params.TransferId.String(),
		Reason:      req.Reason,
		CancelledAt: timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, transferspublic.ErrTransferNotFound):
			r := gen.CancelTransferNotFound(errResp("transfer not found"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrTransferNotCancellable):
			r := gen.CancelTransferConflict(errResp("transfer not cancellable"))
			return &r, nil
		case errors.Is(err, transferspublic.ErrInvalidTransferRequest), command.IsRejected(err):
			r := gen.CancelTransferBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.CancelTransferInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}

	summary, err := query.Execute[*transfersqueriesv1.TransferSummary](ctx, h.queryBus, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		r := gen.CancelTransferInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenTransferSummary(summary), nil
}

func toGenTransferSummary(s *transfersqueriesv1.TransferSummary) *gen.TransferSummary {
	out := &gen.TransferSummary{
		TransferID:              uuid.MustParse(s.GetTransferId()),
		SourceAccountID:         uuid.MustParse(s.GetSourceAccountId()),
		DestinationAccountID:    uuid.MustParse(s.GetDestinationAccountId()),
		BeneficiaryName:         s.GetBeneficiaryName(),
		BeneficiaryAccountLast4: s.GetBeneficiaryAccountLast4(),
		BeneficiaryRoutingLast4: s.GetBeneficiaryRoutingLast4(),
		AmountMinor:             s.GetAmountMinor(),
		Currency:                s.GetCurrency(),
		IdempotencyKey:          s.GetIdempotencyKey(),
		Status:                  s.GetStatus(),
		CreatedBy:               s.GetCreatedBy(),
		RequiresApproval:        gen.NewOptBool(s.GetRequiresApproval()),
		Version:                 s.GetVersion(),
		CreatedAt:               s.GetCreatedAt().AsTime().UTC(),
		UpdatedAt:               s.GetUpdatedAt().AsTime().UTC(),
	}
	if s.Reference != nil {
		out.Reference = gen.NewOptString(s.GetReference())
	}
	if s.GetProviderRef() != "" {
		out.ProviderRef = gen.NewOptString(s.GetProviderRef())
	}
	if s.GetFailureReason() != "" {
		out.FailureReason = gen.NewOptString(s.GetFailureReason())
	}
	if s.GetCancelReason() != "" {
		out.CancelReason = gen.NewOptString(s.GetCancelReason())
	}
	if s.GetApprovedBy() != "" {
		out.ApprovedBy = gen.NewOptString(s.GetApprovedBy())
	}
	if s.ApprovalReason != nil {
		out.ApprovalReason = gen.NewOptString(s.GetApprovalReason())
	}
	if ts := s.GetApprovedAt(); ts != nil && ts.IsValid() {
		out.ApprovedAt = gen.NewOptDateTime(ts.AsTime().UTC())
	}
	if s.GetRejectedBy() != "" {
		out.RejectedBy = gen.NewOptString(s.GetRejectedBy())
	}
	if s.RejectionReason != nil {
		out.RejectionReason = gen.NewOptString(s.GetRejectionReason())
	}
	if ts := s.GetRejectedAt(); ts != nil && ts.IsValid() {
		out.RejectedAt = gen.NewOptDateTime(ts.AsTime().UTC())
	}
	if s.GetReversedBy() != "" {
		out.ReversedBy = gen.NewOptString(s.GetReversedBy())
	}
	if s.GetReversalReason() != "" {
		out.ReversalReason = gen.NewOptString(s.GetReversalReason())
	}
	if ts := s.GetReversedAt(); ts != nil && ts.IsValid() {
		out.ReversedAt = gen.NewOptDateTime(ts.AsTime().UTC())
	}
	return out
}
