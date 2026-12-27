package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

func (h *Handler) OpenAccount(ctx context.Context, req *gen.OpenAccountRequest) (gen.OpenAccountRes, error) {
	id := uuid.New().String()
	cmd := &ledgercommandsv1.OpenAccount{
		AccountId:      id,
		OwnerName:      req.OwnerName,
		AccountNumber:  req.AccountNumber,
		RoutingNumber:  req.RoutingNumber,
		AccountType:    string(req.AccountType),
		Currency:       req.Currency,
		AllowOverdraft: req.AllowOverdraft.Value,
		OpenedAt:       timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, ledgerpublic.ErrDuplicateAccount):
			r := gen.OpenAccountConflict(errResp("duplicate account"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrInvalidAccountRequest), command.IsRejected(err):
			r := gen.OpenAccountBadRequest(errResp("invalid account request"))
			return &r, nil
		default:
			r := gen.OpenAccountInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}

	summary, err := query.Execute[*ledgerqueriesv1.AccountSummary](ctx, h.queryBus, &ledgerqueriesv1.GetAccount{AccountId: id})
	if err != nil {
		r := gen.OpenAccountInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenAccountSummary(summary), nil
}

func (h *Handler) GetAccount(ctx context.Context, params gen.GetAccountParams) (gen.GetAccountRes, error) {
	summary, err := query.Execute[*ledgerqueriesv1.AccountSummary](ctx, h.queryBus, &ledgerqueriesv1.GetAccount{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, ledgerpublic.ErrAccountNotFound):
			r := gen.GetAccountNotFound(errResp("account not found"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrInvalidAccountRequest):
			r := gen.GetAccountBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.GetAccountInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	return toGenAccountSummary(summary), nil
}

func (h *Handler) ListAccounts(ctx context.Context, params gen.ListAccountsParams) (gen.ListAccountsRes, error) {
	var limit, offset int32
	if params.Limit.Set {
		limit = clampInt32(params.Limit.Value)
	}
	if params.Offset.Set {
		offset = clampInt32(params.Offset.Value)
	}
	res, err := query.Execute[*ledgerqueriesv1.ListAccountsResult](ctx, h.queryBus, &ledgerqueriesv1.ListAccounts{
		Status: params.Status.Value,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		r := gen.ListAccountsInternalServerError(errResp("internal error"))
		return &r, nil
	}
	items := make([]gen.AccountSummary, 0, len(res.GetAccounts()))
	for _, s := range res.GetAccounts() {
		items = append(items, *toGenAccountSummary(s))
	}
	return &gen.ListAccountsResponse{
		Accounts: items,
		Total:    res.GetTotal(),
	}, nil
}

func (h *Handler) FreezeAccount(ctx context.Context, req *gen.FreezeAccountRequest, params gen.FreezeAccountParams) (gen.FreezeAccountRes, error) {
	cmd := &ledgercommandsv1.FreezeAccount{
		AccountId: params.AccountId.String(),
		Reason:    req.Reason,
		FrozenAt:  timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, ledgerpublic.ErrAccountNotFound):
			r := gen.FreezeAccountNotFound(errResp("account not found"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrAccountNotActive):
			r := gen.FreezeAccountConflict(errResp("account not active"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrInvalidAccountRequest), command.IsRejected(err):
			r := gen.FreezeAccountBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.FreezeAccountInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}

	summary, err := query.Execute[*ledgerqueriesv1.AccountSummary](ctx, h.queryBus, &ledgerqueriesv1.GetAccount{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		r := gen.FreezeAccountInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenAccountSummary(summary), nil
}

func (h *Handler) CloseAccount(ctx context.Context, params gen.CloseAccountParams) (gen.CloseAccountRes, error) {
	cmd := &ledgercommandsv1.CloseAccount{
		AccountId: params.AccountId.String(),
		ClosedAt:  timestamppb.New(time.Now().UTC()),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		switch {
		case errors.Is(err, ledgerpublic.ErrAccountNotFound):
			r := gen.CloseAccountNotFound(errResp("account not found"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrAccountNonZeroBalance):
			r := gen.CloseAccountConflict(errResp("account has non-zero balance"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrAccountNotActive):
			r := gen.CloseAccountConflict(errResp("account not active"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrInvalidAccountRequest), command.IsRejected(err):
			r := gen.CloseAccountBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.CloseAccountInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}

	summary, err := query.Execute[*ledgerqueriesv1.AccountSummary](ctx, h.queryBus, &ledgerqueriesv1.GetAccount{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		r := gen.CloseAccountInternalServerError(errResp("internal error"))
		return &r, nil
	}
	return toGenAccountSummary(summary), nil
}

func toGenAccountSummary(s *ledgerqueriesv1.AccountSummary) *gen.AccountSummary {
	out := &gen.AccountSummary{
		AccountID:          uuid.MustParse(s.GetAccountId()),
		OwnerName:          s.GetOwnerName(),
		AccountNumberLast4: s.GetAccountNumberLast4(),
		RoutingNumberLast4: s.GetRoutingNumberLast4(),
		AccountType:        s.GetAccountType(),
		Currency:           s.GetCurrency(),
		AllowOverdraft:     s.GetAllowOverdraft(),
		Status:             s.GetStatus(),
		Version:            s.GetVersion(),
		OpenedAt:           s.GetOpenedAt().AsTime().UTC(),
		UpdatedAt:          s.GetUpdatedAt().AsTime().UTC(),
	}
	if s.GetFreezeReason() != "" {
		out.FreezeReason = gen.NewOptString(s.GetFreezeReason())
	}
	return out
}
