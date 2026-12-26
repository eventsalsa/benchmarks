package rest

import (
	"context"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transferscommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transfersqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

func toTransferResponse(v *transfersqueriesv1.TransferView) oapi.TransferResponse {
	id, _ := uuid.Parse(v.GetTransferId())
	srcID, _ := uuid.Parse(v.GetSourceAccountId())
	dstID, _ := uuid.Parse(v.GetDestinationAccountId())
	res := oapi.TransferResponse{
		TransferID:           id,
		SourceAccountID:      srcID,
		DestinationAccountID: dstID,
		AmountCents:          v.GetAmountCents(),
		Currency:             v.GetCurrency(),
		AccountLast4:         v.GetAccountLast4(),
		ExternalReference:    v.GetExternalReference(),
		Status:               oapi.TransferResponseStatus(v.GetStatus()),
		InitiatedAt:          v.GetInitiatedAt().AsTime().UTC(),
	}
	if v.GetProviderEventId() != "" {
		res.ProviderEventID = oapi.NewOptString(v.GetProviderEventId())
	}
	if v.GetFailureReason() != "" {
		res.FailureReason = oapi.NewOptString(v.GetFailureReason())
	}
	if ts := v.GetSettledAt(); ts != nil && ts.IsValid() {
		res.SettledAt = oapi.NewOptDateTime(ts.AsTime().UTC())
	}
	if ts := v.GetFailedAt(); ts != nil && ts.IsValid() {
		res.FailedAt = oapi.NewOptDateTime(ts.AsTime().UTC())
	}
	return res
}

// InitiateTransfer handles POST /v1/transfers.
func (h *Handler) InitiateTransfer(ctx context.Context, req *oapi.InitiateTransferRequest) (oapi.InitiateTransferRes, error) {
	// Cross-check source/destination accounts and matching currency before dispatching.
	src, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, h.ledgerQry, &ledgerqueriesv1.GetAccount{
		AccountId: req.SourceAccountID.String(),
	})
	if err != nil {
		return mapError(transferspub.ErrInvalidTransfer), nil
	}
	dst, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, h.ledgerQry, &ledgerqueriesv1.GetAccount{
		AccountId: req.DestinationAccountID.String(),
	})
	if err != nil {
		return mapError(transferspub.ErrInvalidTransfer), nil
	}
	if src.GetCurrency() != req.Currency || dst.GetCurrency() != req.Currency {
		return mapError(transferspub.ErrInvalidTransfer), nil
	}

	transferID := uuid.NewV7()
	if req.TransferID.Set {
		transferID = req.TransferID.Value
	}
	now := time.Now().UTC()
	err = h.transfersCmd.Dispatch(ctx, &transferscommandsv1.InitiateTransfer{
		TransferId:           transferID.String(),
		SourceAccountId:      req.SourceAccountID.String(),
		DestinationAccountId: req.DestinationAccountID.String(),
		AmountCents:          req.AmountCents,
		Currency:             req.Currency,
		AccountNumber:        req.AccountNumber,
		RoutingNumber:        req.RoutingNumber,
		ExternalReference:    req.ExternalReference,
		InitiatedAt:          timestamppb.New(now),
	})
	if err != nil {
		return mapError(err), nil
	}
	view, err := query.Execute[*transfersqueriesv1.TransferView](ctx, h.transfersQry, &transfersqueriesv1.GetTransfer{
		TransferId: transferID.String(),
	})
	if err != nil {
		return mapError(err), nil
	}
	res := toTransferResponse(view)
	return &res, nil
}

// ListTransfers handles GET /v1/transfers.
func (h *Handler) ListTransfers(ctx context.Context) (oapi.ListTransfersRes, error) {
	list, err := query.Execute[*transfersqueriesv1.TransferList](ctx, h.transfersQry, &transfersqueriesv1.ListTransfers{})
	if err != nil {
		return mapError(err), nil
	}
	out := make([]oapi.TransferResponse, 0, len(list.GetTransfers()))
	for _, t := range list.GetTransfers() {
		out = append(out, toTransferResponse(t))
	}
	return &oapi.TransferListResponse{Transfers: out}, nil
}

// GetTransfer handles GET /v1/transfers/{transferId}.
func (h *Handler) GetTransfer(ctx context.Context, params oapi.GetTransferParams) (oapi.GetTransferRes, error) {
	view, err := query.Execute[*transfersqueriesv1.TransferView](ctx, h.transfersQry, &transfersqueriesv1.GetTransfer{
		TransferId: params.TransferId.String(),
	})
	if err != nil {
		return mapError(err), nil
	}
	res := toTransferResponse(view)
	return &res, nil
}
