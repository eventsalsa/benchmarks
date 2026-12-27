package cqrs

import (
	"context"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	cmdsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/pgerr"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// OpenAccountHandler handles *cmdsv1.OpenAccount.
type OpenAccountHandler struct {
	inner command.Handler[domain.OpenAccount]
}

// NewOpenAccountHandler constructs an OpenAccountHandler.
func NewOpenAccountHandler(rt *LedgerRuntime) (*OpenAccountHandler, error) {
	inner, err := persistence.NewCommandHandler(
		rt.AccountAdapter,
		func(cmd domain.OpenAccount) string { return cmd.AccountID },
		domain.DecideOpenAccount,
	)
	if err != nil {
		return nil, err
	}
	return &OpenAccountHandler{inner: inner}, nil
}

// Handle opens a zero-balance account, mapping unique code violations to ErrDuplicateAccountCode.
func (h *OpenAccountHandler) Handle(ctx context.Context, pb *cmdsv1.OpenAccount) error {
	if pb == nil {
		return domain.ErrInvalidAccountRequest
	}
	acctType, ok := mapProtoAccountType(pb.GetAccountType())
	if !ok {
		return domain.ErrInvalidAccountRequest
	}
	openedAt, ok := timestamps.ToTime(pb.GetOpenedAt())
	if !ok {
		openedAt = time.Now().UTC()
	}
	cmd := domain.OpenAccount{
		AccountID:   strings.TrimSpace(pb.GetAccountId()),
		Code:        strings.TrimSpace(pb.GetCode()),
		Name:        strings.TrimSpace(pb.GetName()),
		AccountType: acctType,
		Currency:    strings.TrimSpace(pb.GetCurrency()),
		OpenedBy:    strings.TrimSpace(pb.GetOpenedBy()),
		OpenedAt:    openedAt,
	}

	err := h.inner.Handle(ctx, cmd)
	if pgerr.IsUniqueViolation(err) {
		return domain.ErrDuplicateAccountCode
	}
	return err
}

func mapProtoAccountType(t cmdsv1.AccountType) (string, bool) {
	switch t {
	case cmdsv1.AccountType_ACCOUNT_TYPE_ASSET:
		return domain.AccountTypeAsset, true
	case cmdsv1.AccountType_ACCOUNT_TYPE_LIABILITY:
		return domain.AccountTypeLiability, true
	case cmdsv1.AccountType_ACCOUNT_TYPE_EQUITY:
		return domain.AccountTypeEquity, true
	case cmdsv1.AccountType_ACCOUNT_TYPE_REVENUE:
		return domain.AccountTypeRevenue, true
	case cmdsv1.AccountType_ACCOUNT_TYPE_EXPENSE:
		return domain.AccountTypeExpense, true
	default:
		return "", false
	}
}
