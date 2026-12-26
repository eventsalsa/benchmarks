package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideOpenAccount validates and emits AccountOpened for a new account.
func DecideOpenAccount(state Account, cmd OpenAccount) ([]any, error) {
	if state.Opened {
		return nil, ErrAccountExists
	}
	if strings.TrimSpace(cmd.AccountID) == "" ||
		strings.TrimSpace(cmd.OwnerName) == "" ||
		!shared.IsValidCurrency(cmd.Currency) ||
		strings.TrimSpace(cmd.AccountNumber) == "" ||
		strings.TrimSpace(cmd.RoutingNumber) == "" {
		return nil, ErrInvalidAccount
	}
	return []any{
		eventsv1.AccountOpened{
			AccountID:     cmd.AccountID,
			OwnerName:     strings.TrimSpace(cmd.OwnerName),
			Currency:      cmd.Currency,
			AccountNumber: strings.TrimSpace(cmd.AccountNumber),
			RoutingNumber: strings.TrimSpace(cmd.RoutingNumber),
			OpenedAt:      cmd.OpenedAt.UTC(),
		},
	}, nil
}
