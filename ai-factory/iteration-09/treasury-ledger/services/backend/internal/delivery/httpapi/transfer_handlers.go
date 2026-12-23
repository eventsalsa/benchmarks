package httpapi

import (
	"context"
	"net/http"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	transferscommands "example.com/treasury-ledger/internal/component/transfers/public/commands/v1"
	transfersqueries "example.com/treasury-ledger/internal/component/transfers/public/queries/v1"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// CreateTransfer implements POST /v1/transfers.
func (h *Handler) CreateTransfer(ctx context.Context, req *ogen.CreateTransferRequest) (*ogen.TransferSummary, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, errorResponse(http.StatusUnauthorized, "unauthorized", "missing bearer principal")
	}
	customerID, err := uuid.Parse(principal.PrincipalID)
	if err != nil {
		return nil, errorResponse(http.StatusUnauthorized, "unauthorized", "invalid customer principal")
	}
	transferID := uuid.NewV7()
	now := h.clock().UTC()
	err = h.commands.Dispatch(ctx, transferscommands.CreateTransfer{
		TransferID:               transferID.String(),
		CustomerID:               customerID.String(),
		AmountMinor:              req.AmountMinor,
		Currency:                 req.Currency,
		SourceAccountHolder:      req.SourceAccount.AccountHolder,
		SourceAccountNumber:      req.SourceAccount.AccountNumber,
		SourceBankCode:           req.SourceAccount.BankCode,
		DestinationAccountHolder: req.DestinationAccount.AccountHolder,
		DestinationAccountNumber: req.DestinationAccount.AccountNumber,
		DestinationBankCode:      req.DestinationAccount.BankCode,
		CreatedAt:                now,
	})
	if err != nil {
		return nil, mapTransfersCommandError(err)
	}
	summary, err := query.Execute[transfersqueries.TransferSummary](ctx, h.queries, transfersqueries.GetTransfer{
		TransferID: transferID.String(),
	})
	if err != nil {
		return nil, mapTransfersQueryError(err)
	}
	out, err := toOgenTransferSummary(summary)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	return &out, nil
}

// GetTransfer implements GET /v1/transfers/{transfer_id}.
func (h *Handler) GetTransfer(ctx context.Context, params ogen.GetTransferParams) (*ogen.TransferSummary, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, errorResponse(http.StatusUnauthorized, "unauthorized", "missing bearer principal")
	}
	summary, err := query.Execute[transfersqueries.TransferSummary](ctx, h.queries, transfersqueries.GetTransfer{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		return nil, mapTransfersQueryError(err)
	}
	ownerID, err := uuid.Parse(summary.CustomerID)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	principalID, err := uuid.Parse(principal.PrincipalID)
	if err != nil {
		return nil, errorResponse(http.StatusUnauthorized, "unauthorized", "invalid customer principal")
	}
	if ownerID != principalID {
		return nil, errorResponse(http.StatusForbidden, "forbidden", "transfer belongs to another customer")
	}
	out, err := toOgenTransferSummary(summary)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	return &out, nil
}
