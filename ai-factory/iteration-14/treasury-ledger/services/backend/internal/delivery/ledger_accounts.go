package delivery

import (
	"context"
	"errors"
	"google.golang.org/protobuf/types/known/timestamppb"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/openapi"
)

// OpenAccount dispatches *cmdsv1.OpenAccount onto command.Bus.
func (h *Handler) OpenAccount(ctx context.Context, req *openapi.OpenAccountRequest) (openapi.OpenAccountRes, error) {
	acctID := uuid.New().String()
	if req.AccountID.IsSet() {
		acctID = req.AccountID.Value.String()
	}
	cmd := &cmdsv1.OpenAccount{
		AccountId:   acctID,
		Code:        req.Code,
		Name:        req.Name,
		AccountType: toProtoAccountType(req.AccountType),
		Currency:    req.Currency,
		OpenedBy:    actorSubject(ctx),
		OpenedAt:    timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.OpenAccountBadRequest{Code: "invalid_request", Message: "invalid account request"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.OpenAccountConflict{Code: "conflict", Message: "account conflict"}, nil
		default:
			h.logger.Error("openAccount failed", "error", err)
			return &openapi.OpenAccountInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	parsedID, _ := uuid.Parse(acctID)
	return &openapi.AccountAcceptedResponse{AccountID: parsedID, Status: "open"}, nil
}

// ListAccounts queries *queriesv1.ListAccounts via query.Execute.
func (h *Handler) ListAccounts(ctx context.Context, params openapi.ListAccountsParams) (openapi.ListAccountsRes, error) {
	limit, ok := safeInt32(params.Limit.Or(20))
	if !ok {
		return &openapi.ListAccountsBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	offset, ok := safeInt32(params.Offset.Or(0))
	if !ok {
		return &openapi.ListAccountsBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
	}
	q := &queriesv1.ListAccounts{
		Status:      params.Status.Or(""),
		Currency:    params.Currency.Or(""),
		AccountType: params.AccountType.Or(""),
		Limit:       limit,
		Offset:      offset,
	}
	resp, err := query.Execute[*queriesv1.ListAccountsResponse](ctx, h.queryBus, q)
	if err != nil {
		if errors.Is(err, public.ErrInvalidRequest) {
			return &openapi.ListAccountsBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		}
		h.logger.Error("listAccounts failed", "error", err)
		return &openapi.ListAccountsInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
	}
	items := make([]openapi.AccountBalance, 0, len(resp.GetItems()))
	for _, it := range resp.GetItems() {
		items = append(items, toOASAccountBalance(it))
	}
	return &openapi.ListAccountsResponse{Items: items, Total: resp.GetTotal()}, nil
}

// GetAccount queries *queriesv1.GetAccount via query.Execute.
func (h *Handler) GetAccount(ctx context.Context, params openapi.GetAccountParams) (openapi.GetAccountRes, error) {
	resp, err := query.Execute[*queriesv1.AccountBalance](ctx, h.queryBus, &queriesv1.GetAccount{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.GetAccountBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.GetAccountNotFound{Code: "not_found", Message: "account not found"}, nil
		default:
			h.logger.Error("getAccount failed", "error", err)
			return &openapi.GetAccountInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	out := toOASAccountBalance(resp)
	return &out, nil
}

// CloseAccount dispatches *cmdsv1.CloseAccount onto command.Bus.
func (h *Handler) CloseAccount(ctx context.Context, req *openapi.CloseAccountRequest, params openapi.CloseAccountParams) (openapi.CloseAccountRes, error) {
	cmd := &cmdsv1.CloseAccount{
		AccountId: params.AccountId.String(),
		ClosedBy:  actorSubject(ctx),
		Reason:    req.Reason,
		ClosedAt:  timestamppb.New(time.Now().UTC()),
	}
	err := h.cmdBus.Dispatch(ctx, cmd)
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidRequest):
			return &openapi.CloseAccountBadRequest{Code: "invalid_request", Message: "invalid request"}, nil
		case errors.Is(err, public.ErrNotFound):
			return &openapi.CloseAccountNotFound{Code: "not_found", Message: "account not found"}, nil
		case errors.Is(err, public.ErrConflict):
			return &openapi.CloseAccountConflict{Code: "conflict", Message: "account conflict"}, nil
		default:
			h.logger.Error("closeAccount failed", "error", err)
			return &openapi.CloseAccountInternalServerError{Code: "internal_error", Message: "internal server error"}, nil
		}
	}
	return &openapi.AccountAcceptedResponse{AccountID: params.AccountId, Status: "closed"}, nil
}

func toProtoAccountType(t openapi.AccountType) cmdsv1.AccountType {
	switch t {
	case openapi.AccountTypeAsset:
		return cmdsv1.AccountType_ACCOUNT_TYPE_ASSET
	case openapi.AccountTypeLiability:
		return cmdsv1.AccountType_ACCOUNT_TYPE_LIABILITY
	case openapi.AccountTypeEquity:
		return cmdsv1.AccountType_ACCOUNT_TYPE_EQUITY
	case openapi.AccountTypeRevenue:
		return cmdsv1.AccountType_ACCOUNT_TYPE_REVENUE
	case openapi.AccountTypeExpense:
		return cmdsv1.AccountType_ACCOUNT_TYPE_EXPENSE
	default:
		return cmdsv1.AccountType_ACCOUNT_TYPE_UNSPECIFIED
	}
}

func toOASAccountBalance(it *queriesv1.AccountBalance) openapi.AccountBalance {
	id, _ := uuid.Parse(it.GetAccountId())
	return openapi.AccountBalance{
		AccountID:        id,
		Code:             it.GetCode(),
		Name:             it.GetName(),
		AccountType:      it.GetAccountType(),
		Currency:         it.GetCurrency(),
		Status:           it.GetStatus(),
		DebitTotalMinor:  it.GetDebitTotalMinor(),
		CreditTotalMinor: it.GetCreditTotalMinor(),
		BalanceMinor:     it.GetBalanceMinor(),
		Version:          it.GetVersion(),
		CreatedAt:        it.GetCreatedAt().AsTime().UTC(),
		UpdatedAt:        it.GetUpdatedAt().AsTime().UTC(),
	}
}
