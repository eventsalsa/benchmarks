package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

// Account holds the evolved aggregate state for a ledger account.
type Account struct {
	ID          uuid.UUID
	Code        string
	Name        string
	AccountType string
	Currency    string
	Opened      bool
	OpenedAt    time.Time
}

// OpenAccount requests opening a new ledger account.
type OpenAccount struct {
	AccountID   uuid.UUID
	Code        string
	Name        string
	AccountType string
	Currency    string
	OpenedAt    time.Time
}

// InitialAccount returns an empty Account state for stream id.
func InitialAccount(id string) Account {
	parsed, _ := uuid.Parse(id)
	return Account{ID: parsed}
}

// EvolveAccount applies a single domain event to Account.
func EvolveAccount(state Account, event any) Account {
	if ev, ok := event.(eventsv1.AccountOpened); ok {
		state.ID = ev.AccountID
		state.Code = ev.Code
		state.Name = ev.Name
		state.AccountType = ev.AccountType
		state.Currency = ev.Currency
		state.Opened = true
		state.OpenedAt = ev.OpenedAt
	}
	return state
}

// DecideOpenAccount validates and emits AccountOpened (noop if already opened with same code).
func DecideOpenAccount(state Account, cmd OpenAccount) ([]any, error) {
	if cmd.AccountID == uuid.Nil() {
		return nil, ErrInvalidAccount
	}
	code := strings.TrimSpace(cmd.Code)
	name := strings.TrimSpace(cmd.Name)
	if code == "" || name == "" {
		return nil, ErrInvalidAccount
	}
	if cmd.Currency != "USD" && cmd.Currency != "EUR" {
		return nil, ErrUnsupportedCurrency
	}
	accountType := strings.ToUpper(strings.TrimSpace(cmd.AccountType))
	switch accountType {
	case "ASSET", "LIABILITY", "EQUITY", "REVENUE", "EXPENSE":
	default:
		return nil, ErrInvalidAccountType
	}
	if state.Opened {
		if state.Code == code {
			return nil, nil
		}
		return nil, ErrDuplicateAccountCode
	}
	return []any{
		eventsv1.AccountOpened{
			AccountID:   cmd.AccountID,
			Code:        code,
			Name:        name,
			AccountType: accountType,
			Currency:    cmd.Currency,
			OpenedAt:    cmd.OpenedAt.UTC(),
		},
	}, nil
}
