package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// Account is the aggregate state for a treasury ledger account.
type Account struct {
	ID            string
	OwnerName     string
	Currency      string
	AccountNumber string
	RoutingNumber string
	Opened        bool
	OpenedAt      time.Time
}

// InitialAccount returns the empty initial state for an Account aggregate stream.
func InitialAccount(id string) Account {
	return Account{ID: id}
}

// EvolveAccount folds a domain event into the Account aggregate state.
func EvolveAccount(state Account, event any) Account {
	switch ev := event.(type) {
	case eventsv1.AccountOpened:
		state.ID = ev.AccountID
		state.OwnerName = ev.OwnerName
		state.Currency = ev.Currency
		state.AccountNumber = ev.AccountNumber
		state.RoutingNumber = ev.RoutingNumber
		state.Opened = true
		state.OpenedAt = ev.OpenedAt.UTC()
	}
	return state
}
