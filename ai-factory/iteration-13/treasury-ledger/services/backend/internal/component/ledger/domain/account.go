// Package domain contains the pure Ledger aggregates (Account, JournalEntry),
// commands, policies, and business invariants with zero infrastructure dependencies.
package domain

import (
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// AccountStatus captures the lifecycle state of a ledger Account.
type AccountStatus string

const (
	AccountStatusNone   AccountStatus = ""
	AccountStatusActive AccountStatus = "active"
	AccountStatusFrozen AccountStatus = "frozen"
	AccountStatusClosed AccountStatus = "closed"
)

// ValidAccountType reports whether t is a supported ledger account type.
func ValidAccountType(t string) bool {
	switch t {
	case "asset", "liability", "treasury", "clearing":
		return true
	default:
		return false
	}
}

// Account is the event-sourced aggregate root for a treasury ledger account.
type Account struct {
	ID             string
	OwnerName      string
	AccountNumber  string
	RoutingNumber  string
	AccountType    string
	Currency       string
	AllowOverdraft bool
	Status         AccountStatus
	FreezeReason   string
	OpenedAt       time.Time
	UpdatedAt      time.Time
	Exists         bool
}

// InitialAccount returns the initial empty Account state for a stream ID.
func InitialAccount(id string) Account {
	return Account{ID: id}
}

// EvolveAccount applies a committed Account event to produce the next state.
func EvolveAccount(state Account, event any) Account {
	switch ev := event.(type) {
	case eventsv1.AccountOpened:
		state.ID = ev.AccountID
		state.OwnerName = ev.OwnerName
		state.AccountNumber = ev.AccountNumber
		state.RoutingNumber = ev.RoutingNumber
		state.AccountType = ev.AccountType
		state.Currency = ev.Currency
		state.AllowOverdraft = ev.AllowOverdraft
		state.Status = AccountStatusActive
		state.OpenedAt = ev.OpenedAt
		state.UpdatedAt = ev.OpenedAt
		state.Exists = true
	case *eventsv1.AccountOpened:
		if ev != nil {
			return EvolveAccount(state, *ev)
		}
	case eventsv1.AccountFrozen:
		state.Status = AccountStatusFrozen
		state.FreezeReason = ev.Reason
		state.UpdatedAt = ev.FrozenAt
	case *eventsv1.AccountFrozen:
		if ev != nil {
			return EvolveAccount(state, *ev)
		}
	case eventsv1.AccountClosed:
		state.Status = AccountStatusClosed
		state.UpdatedAt = ev.ClosedAt
	case *eventsv1.AccountClosed:
		if ev != nil {
			return EvolveAccount(state, *ev)
		}
	}
	return state
}
