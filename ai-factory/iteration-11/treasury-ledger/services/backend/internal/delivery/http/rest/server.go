package rest

import (
	"context"
	"errors"
	"net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/ogen-go/ogen/ogenerrors"

	ledgerpub "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgercmd "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerq "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	transferspub "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	transfercmd "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/commands/v1"
	transferq "github.com/example/treasury-ledger/services/backend/internal/component/transfers/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/gen"
)

// Handler implements the generated ogen HTTP REST API delegating exclusively to CQRS buses.
type Handler struct {
	cmdBus   *command.Bus
	queryBus *query.Bus
}

// NewHandler builds a REST API handler.
func NewHandler(cmdBus *command.Bus, queryBus *query.Bus) *Handler {
	return &Handler{
		cmdBus:   cmdBus,
		queryBus: queryBus,
	}
}

func (h *Handler) Healthz(_ context.Context) (*gen.HealthzOK, error) {
	return &gen.HealthzOK{Status: "ok"}, nil
}

func (h *Handler) OpenAccount(ctx context.Context, req *gen.OpenAccountRequest) (gen.OpenAccountRes, error) {
	err := h.cmdBus.Dispatch(ctx, &ledgercmd.OpenAccount{
		AccountId:   req.AccountID,
		Code:        req.Code,
		Name:        req.Name,
		AccountType: req.AccountType,
		Currency:    req.Currency,
	})
	if err != nil {
		switch {
		case errors.Is(err, ledgerpub.ErrDuplicateAccountCode):
			return &gen.OpenAccountConflict{Error: "duplicate account code"}, nil
		case command.IsRejected(err):
			return &gen.OpenAccountBadRequest{Error: "invalid account request"}, nil
		default:
			return nil, errors.New("internal error")
		}
	}

	view, err := query.Execute[*ledgerq.AccountView](ctx, h.queryBus, &ledgerq.GetAccount{AccountId: req.AccountID})
	if err != nil || view == nil {
		return nil, errors.New("internal error")
	}
	res := toAccountResponse(view)
	return &res, nil
}

func (h *Handler) ListAccounts(ctx context.Context, params gen.ListAccountsParams) (gen.ListAccountsRes, error) {
	limit := int32(50)
	if params.Limit.IsSet() {
		limit = params.Limit.Value
	}
	resp, err := query.Execute[*ledgerq.ListAccountsResponse](ctx, h.queryBus, &ledgerq.ListAccounts{Limit: limit})
	if err != nil {
		return nil, errors.New("internal error")
	}
	items := make([]gen.AccountResponse, 0, len(resp.GetAccounts()))
	for _, a := range resp.GetAccounts() {
		items = append(items, toAccountResponse(a))
	}
	return &gen.ListAccountsResponse{Accounts: items}, nil
}

func (h *Handler) GetAccount(ctx context.Context, params gen.GetAccountParams) (gen.GetAccountRes, error) {
	view, err := query.Execute[*ledgerq.AccountView](ctx, h.queryBus, &ledgerq.GetAccount{AccountId: params.AccountID})
	if err != nil {
		return nil, errors.New("internal error")
	}
	if view == nil {
		return &gen.GetAccountNotFound{Error: "account not found"}, nil
	}
	res := toAccountResponse(view)
	return &res, nil
}

func (h *Handler) ListLedgerEntries(ctx context.Context, params gen.ListLedgerEntriesParams) (gen.ListLedgerEntriesRes, error) {
	limit := int32(50)
	if params.Limit.IsSet() {
		limit = params.Limit.Value
	}
	resp, err := query.Execute[*ledgerq.ListLedgerEntriesResponse](ctx, h.queryBus, &ledgerq.ListLedgerEntries{
		TransferId: params.TransferID.Or(""),
		AccountId:  params.AccountID.Or(""),
		Limit:      limit,
	})
	if err != nil {
		return nil, errors.New("internal error")
	}
	items := make([]gen.LedgerEntryResponse, 0, len(resp.GetEntries()))
	for _, e := range resp.GetEntries() {
		items = append(items, gen.LedgerEntryResponse{
			EntryID:           e.GetEntryId(),
			TransferID:        e.GetTransferId(),
			DebitAccountID:    e.GetDebitAccountId(),
			CreditAccountID:   e.GetCreditAccountId(),
			AmountCents:       e.GetAmountCents(),
			Currency:          e.GetCurrency(),
			ProviderReference: e.GetProviderReference(),
			PostedAt:          e.GetPostedAt().AsTime().UTC().Format(time.RFC3339),
		})
	}
	return &gen.ListLedgerEntriesResponse{Entries: items}, nil
}

func (h *Handler) InitiateTransfer(ctx context.Context, req *gen.InitiateTransferRequest) (gen.InitiateTransferRes, error) {
	// Verify matching currencies between source and destination accounts when they exist in ledger.
	srcAcct, err := query.Execute[*ledgerq.AccountView](ctx, h.queryBus, &ledgerq.GetAccount{AccountId: req.SourceAccountID})
	if err != nil {
		return &gen.InitiateTransferBadRequest{Error: "invalid source account"}, nil
	}
	dstAcct, err := query.Execute[*ledgerq.AccountView](ctx, h.queryBus, &ledgerq.GetAccount{AccountId: req.DestinationAccountID})
	if err != nil {
		return &gen.InitiateTransferBadRequest{Error: "invalid destination account"}, nil
	}
	if srcAcct != nil && srcAcct.GetCurrency() != req.Currency {
		return &gen.InitiateTransferBadRequest{Error: "currency mismatch with source account"}, nil
	}
	if dstAcct != nil && dstAcct.GetCurrency() != req.Currency {
		return &gen.InitiateTransferBadRequest{Error: "currency mismatch with destination account"}, nil
	}

	err = h.cmdBus.Dispatch(ctx, &transfercmd.InitiateTransfer{
		TransferId:           req.TransferID,
		SourceAccountId:      req.SourceAccountID,
		DestinationAccountId: req.DestinationAccountID,
		AmountCents:          req.AmountCents,
		Currency:             req.Currency,
		AccountNumber:        req.AccountNumber,
		RoutingNumber:        req.RoutingNumber,
		IdempotencyKey:       req.IdempotencyKey,
	})
	if err != nil {
		switch {
		case errors.Is(err, transferspub.ErrCurrencyMismatch):
			return &gen.InitiateTransferBadRequest{Error: "currency mismatch"}, nil
		case command.IsRejected(err):
			return &gen.InitiateTransferBadRequest{Error: "invalid transfer request"}, nil
		default:
			return nil, errors.New("internal error")
		}
	}

	view, err := query.Execute[*transferq.TransferView](ctx, h.queryBus, &transferq.GetTransfer{TransferId: req.TransferID})
	if err != nil || view == nil {
		return nil, errors.New("internal error")
	}
	res := toTransferResponse(view)
	return &res, nil
}

func (h *Handler) ListTransfers(ctx context.Context, params gen.ListTransfersParams) (gen.ListTransfersRes, error) {
	limit := int32(50)
	if params.Limit.IsSet() {
		limit = params.Limit.Value
	}
	resp, err := query.Execute[*transferq.ListTransfersResponse](ctx, h.queryBus, &transferq.ListTransfers{Limit: limit})
	if err != nil {
		return nil, errors.New("internal error")
	}
	items := make([]gen.TransferResponse, 0, len(resp.GetTransfers()))
	for _, t := range resp.GetTransfers() {
		items = append(items, toTransferResponse(t))
	}
	return &gen.ListTransfersResponse{Transfers: items}, nil
}

func (h *Handler) GetTransfer(ctx context.Context, params gen.GetTransferParams) (gen.GetTransferRes, error) {
	view, err := query.Execute[*transferq.TransferView](ctx, h.queryBus, &transferq.GetTransfer{TransferId: params.TransferID})
	if err != nil {
		return nil, errors.New("internal error")
	}
	if view == nil {
		return &gen.GetTransferNotFound{Error: "transfer not found"}, nil
	}
	res := toTransferResponse(view)
	return &res, nil
}

func toAccountResponse(v *ledgerq.AccountView) gen.AccountResponse {
	return gen.AccountResponse{
		AccountID:    v.GetAccountId(),
		Code:         v.GetCode(),
		Name:         v.GetName(),
		AccountType:  v.GetAccountType(),
		Currency:     v.GetCurrency(),
		BalanceCents: v.GetBalanceCents(),
		OpenedAt:     v.GetOpenedAt().AsTime().UTC().Format(time.RFC3339),
	}
}

func toTransferResponse(v *transferq.TransferView) gen.TransferResponse {
	res := gen.TransferResponse{
		TransferID:           v.GetTransferId(),
		SourceAccountID:      v.GetSourceAccountId(),
		DestinationAccountID: v.GetDestinationAccountId(),
		AmountCents:          v.GetAmountCents(),
		Currency:             v.GetCurrency(),
		Status:               v.GetStatus(),
		AccountNumberMasked:  v.GetAccountNumberMasked(),
		RoutingNumberMasked:  v.GetRoutingNumberMasked(),
		InitiatedAt:          v.GetInitiatedAt().AsTime().UTC().Format(time.RFC3339),
	}
	if v.GetProviderReference() != "" {
		res.ProviderReference = gen.NewOptString(v.GetProviderReference())
	}
	if v.GetFailureReason() != "" {
		res.FailureReason = gen.NewOptString(v.GetFailureReason())
	}
	if v.GetSettledAt() != nil && v.GetSettledAt().IsValid() {
		res.SettledAt = gen.NewOptString(v.GetSettledAt().AsTime().UTC().Format(time.RFC3339))
	}
	if v.GetFailedAt() != nil && v.GetFailedAt().IsValid() {
		res.FailedAt = gen.NewOptString(v.GetFailedAt().AsTime().UTC().Format(time.RFC3339))
	}
	return res
}

// NewHTTPServer builds an *http.Server serving the ogen API and raw-body settlement webhook.
func NewHTTPServer(addr string, cmdBus *command.Bus, queryBus *query.Bus, bearerToken, webhookSecret string) (*http.Server, error) {
	sec := NewBearerSecurityHandler(bearerToken)
	apiHandler := NewHandler(cmdBus, queryBus)
	ogenSrv, err := gen.NewServer(
		apiHandler,
		sec,
		gen.WithErrorHandler(func(_ context.Context, w http.ResponseWriter, _ *http.Request, err error) {
			var secErr *ogenerrors.SecurityError
			if errors.Is(err, ErrUnauthorized) || errors.As(err, &secErr) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized")
				return
			}
			writeJSONError(w, http.StatusBadRequest, "invalid request")
		}),
	)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("/webhooks/payment-provider/settlement", NewSettlementWebhookHandler(cmdBus, webhookSecret))
	mux.Handle("/", ogenSrv)

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}, nil
}
