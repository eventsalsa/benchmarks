package httpdelivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http/openapi"
)

func (h *Handler) InitiateTransfer(ctx context.Context, req *openapi.InitiateTransferRequest) (openapi.InitiateTransferRes, error) {
	transferID := uuid.NewV7().String()
	if req.TransferID.IsSet() {
		transferID = req.TransferID.Value.String()
	}

	err := h.cmdBus.Dispatch(ctx, cmdv1.InitiateTransfer{
		TransferID:               transferID,
		CustomerID:               req.CustomerID.String(),
		SourceAccountID:          req.SourceAccountID,
		DestinationAccountID:     req.DestinationAccountID,
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		BeneficiaryName:          req.BeneficiaryName,
		BeneficiaryAccountNumber: req.BeneficiaryAccountNumber,
		BeneficiaryRoutingNumber: req.BeneficiaryRoutingNumber,
		IdempotencyKey:           req.IdempotencyKey,
		InitiatedAt:              time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidTransferInput):
			e := openapi.ErrorResponse(errorResponse("invalid_request", "invalid transfer input"))
			return (*openapi.InitiateTransferBadRequest)(&e), nil
		case errors.Is(err, public.ErrDuplicateIdempotencyKey):
			e := openapi.ErrorResponse(errorResponse("conflict", "duplicate idempotency key"))
			return (*openapi.InitiateTransferConflict)(&e), nil
		default:
			return nil, err
		}
	}

	parsed, err := uuid.Parse(transferID)
	if err != nil {
		return nil, err
	}
	return &openapi.TransferAcceptedResponse{TransferID: parsed}, nil
}

func (h *Handler) CancelTransfer(ctx context.Context, req *openapi.CancelTransferRequest, params openapi.CancelTransferParams) (openapi.CancelTransferRes, error) {
	err := h.cmdBus.Dispatch(ctx, cmdv1.CancelTransfer{
		TransferID:  params.TransferID.String(),
		Reason:      req.Reason,
		CancelledAt: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidTransferInput):
			e := openapi.ErrorResponse(errorResponse("invalid_request", "invalid cancellation request"))
			return (*openapi.CancelTransferBadRequest)(&e), nil
		case errors.Is(err, public.ErrTransferNotFound):
			e := openapi.ErrorResponse(errorResponse("not_found", "transfer not found"))
			return (*openapi.CancelTransferNotFound)(&e), nil
		case errors.Is(err, public.ErrInvalidTransferState):
			e := openapi.ErrorResponse(errorResponse("conflict", "transfer cannot be cancelled in its current state"))
			return (*openapi.CancelTransferConflict)(&e), nil
		default:
			return nil, err
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferID}, nil
}

func (h *Handler) EraseTransferBankingDetails(ctx context.Context, params openapi.EraseTransferBankingDetailsParams) (openapi.EraseTransferBankingDetailsRes, error) {
	err := h.cmdBus.Dispatch(ctx, cmdv1.EraseTransferBankingDetails{
		TransferID: params.TransferID.String(),
		ErasedAt:   time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrTransferNotFound):
			e := openapi.ErrorResponse(errorResponse("not_found", "transfer not found"))
			return (*openapi.EraseTransferBankingDetailsNotFound)(&e), nil
		case errors.Is(err, public.ErrInvalidTransferState):
			e := openapi.ErrorResponse(errorResponse("conflict", "transfer is not in a terminal state"))
			return (*openapi.EraseTransferBankingDetailsConflict)(&e), nil
		default:
			return nil, err
		}
	}
	return &openapi.TransferAcceptedResponse{TransferID: params.TransferID}, nil
}

func (h *Handler) GetTransfer(ctx context.Context, params openapi.GetTransferParams) (openapi.GetTransferRes, error) {
	summary, err := query.Execute[qv1.TransferSummary](ctx, h.queryBus, qv1.GetTransfer{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		if errors.Is(err, public.ErrTransferNotFound) {
			e := openapi.ErrorResponse(errorResponse("not_found", "transfer not found"))
			return (*openapi.GetTransferNotFound)(&e), nil
		}
		return nil, err
	}
	dto := toOpenAPITransferSummary(summary)
	return &dto, nil
}

func (h *Handler) ListTransfers(ctx context.Context, params openapi.ListTransfersParams) (openapi.ListTransfersRes, error) {
	q := qv1.ListTransfers{
		AccountNumber: params.AccountNumber.Or(""),
		Status:        params.Status.Or(""),
		Limit:         params.Limit.Or(50),
	}
	if params.CustomerID.IsSet() {
		q.CustomerID = params.CustomerID.Value.String()
	}
	items, err := query.Execute[[]qv1.TransferSummary](ctx, h.queryBus, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.TransferSummary, 0, len(items))
	for _, it := range items {
		out = append(out, toOpenAPITransferSummary(it))
	}
	return &openapi.TransferListResponse{Transfers: out}, nil
}

func (h *Handler) GetTransferAuditLog(ctx context.Context, params openapi.GetTransferAuditLogParams) (openapi.GetTransferAuditLogRes, error) {
	items, err := query.Execute[[]qv1.AuditLogEntry](ctx, h.queryBus, qv1.GetTransferAuditLog{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]openapi.AuditLogEntry, 0, len(items))
	for _, it := range items {
		tid, _ := uuid.Parse(it.TransferID)
		out = append(out, openapi.AuditLogEntry{
			ID:         it.ID,
			TransferID: tid,
			EventType:  it.EventType,
			Detail:     openapi.NewOptString(it.Detail),
			OccurredAt: it.OccurredAt,
		})
	}
	return &openapi.AuditLogListResponse{Entries: out}, nil
}

func toOpenAPITransferSummary(s qv1.TransferSummary) openapi.TransferSummary {
	tid, _ := uuid.Parse(s.TransferID)
	cid, _ := uuid.Parse(s.CustomerID)
	dto := openapi.TransferSummary{
		TransferID:               tid,
		CustomerID:               cid,
		SourceAccountID:          s.SourceAccountID,
		DestinationAccountID:     s.DestinationAccountID,
		AmountMinor:              s.AmountMinor,
		Currency:                 s.Currency,
		Status:                   s.Status,
		ProviderReference:        openapi.NewOptString(s.ProviderReference),
		FailureReason:            openapi.NewOptString(s.FailureReason),
		CancelReason:             openapi.NewOptString(s.CancelReason),
		BeneficiaryName:          openapi.NewOptString(s.BeneficiaryName),
		BeneficiaryAccountNumber: openapi.NewOptString(s.BeneficiaryAccountNumber),
		BeneficiaryRoutingNumber: openapi.NewOptString(s.BeneficiaryRoutingNumber),
		BankingDetailsErased:     s.BankingDetailsErased,
		SettlementNotified:       s.SettlementNotified,
		InitiatedAt:              s.InitiatedAt,
		UpdatedAt:                s.UpdatedAt,
	}
	if s.SubmittedAt != nil {
		dto.SubmittedAt = openapi.NewOptNilDateTime(*s.SubmittedAt)
	}
	if s.SettledAt != nil {
		dto.SettledAt = openapi.NewOptNilDateTime(*s.SettledAt)
	}
	if s.FailedAt != nil {
		dto.FailedAt = openapi.NewOptNilDateTime(*s.FailedAt)
	}
	if s.CancelledAt != nil {
		dto.CancelledAt = openapi.NewOptNilDateTime(*s.CancelledAt)
	}
	if s.ErasedAt != nil {
		dto.ErasedAt = openapi.NewOptNilDateTime(*s.ErasedAt)
	}
	return dto
}
