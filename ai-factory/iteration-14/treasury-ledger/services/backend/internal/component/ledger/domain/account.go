package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// Account holds reconstructed state for an Account aggregate.
type Account struct {
	ID               string
	Code             string
	Name             string
	AccountType      string
	Currency         string
	Status           string
	DebitTotalMinor  int64
	CreditTotalMinor int64
	BalanceMinor     int64
	OpenedBy         string
	ClosedBy         string
	CloseReason      string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// InitialAccount returns the initial empty Account state.
func InitialAccount(id string) Account {
	return Account{ID: id}
}

// EvolveAccount applies an Account domain event to produce the next state.
func EvolveAccount(state Account, ev any) Account {
	switch e := ev.(type) {
	case eventsv1.AccountOpened:
		state.ID = e.AccountID
		state.Code = e.Code
		state.Name = e.Name
		state.AccountType = e.AccountType
		state.Currency = e.Currency
		state.Status = AccountStatusOpen
		state.DebitTotalMinor = 0
		state.CreditTotalMinor = 0
		state.BalanceMinor = 0
		state.OpenedBy = e.OpenedBy
		state.CreatedAt = e.OpenedAt.UTC()
		state.UpdatedAt = e.OpenedAt.UTC()
	case eventsv1.AccountClosed:
		state.Status = AccountStatusClosed
		state.ClosedBy = e.ClosedBy
		state.CloseReason = e.Reason
		state.UpdatedAt = e.ClosedAt.UTC()
	}
	return state
}
