package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideOpenAccount validates OpenAccount invariants and emits AccountOpened.
func DecideOpenAccount(state Account, cmd OpenAccount) ([]any, error) {
	if state.Status != "" {
		return nil, ErrDuplicateAccountCode
	}

	accountID := strings.TrimSpace(cmd.AccountID)
	code := strings.TrimSpace(cmd.Code)
	name := strings.TrimSpace(cmd.Name)
	acctType := strings.TrimSpace(cmd.AccountType)
	currency := strings.TrimSpace(cmd.Currency)
	openedBy := strings.TrimSpace(cmd.OpenedBy)

	if !shared.IsValidUUID(accountID) ||
		code == "" ||
		name == "" ||
		!IsValidAccountType(acctType) ||
		!shared.IsValidCurrency(currency) ||
		openedBy == "" ||
		cmd.OpenedAt.IsZero() {
		return nil, ErrInvalidAccountRequest
	}

	return []any{
		eventsv1.AccountOpened{
			AccountID:   accountID,
			Code:        code,
			Name:        name,
			AccountType: acctType,
			Currency:    currency,
			OpenedBy:    openedBy,
			OpenedAt:    cmd.OpenedAt.UTC(),
		},
	}, nil
}

// DecideCloseAccount closes an existing open account whose balance is zero.
func DecideCloseAccount(state Account, cmd CloseAccount) ([]any, error) {
	if state.Status == "" {
		return nil, ErrAccountNotFound
	}
	if state.Status == AccountStatusClosed {
		return nil, ErrAccountAlreadyClosed
	}
	if state.BalanceMinor != 0 {
		return nil, ErrAccountBalanceNonZero
	}

	closedBy := strings.TrimSpace(cmd.ClosedBy)
	reason := strings.TrimSpace(cmd.Reason)
	if closedBy == "" || reason == "" || cmd.ClosedAt.IsZero() {
		return nil, ErrInvalidAccountRequest
	}

	return []any{
		eventsv1.AccountClosed{
			AccountID: state.ID,
			ClosedBy:  closedBy,
			Reason:    reason,
			ClosedAt:  cmd.ClosedAt.UTC(),
		},
	}, nil
}
