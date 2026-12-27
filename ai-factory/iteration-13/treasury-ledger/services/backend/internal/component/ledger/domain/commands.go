package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/money"
)

// OpenAccount instructs opening a new treasury ledger account.
type OpenAccount struct {
	AccountID      string
	OwnerName      string
	AccountNumber  string
	RoutingNumber  string
	AccountType    string
	Currency       string
	AllowOverdraft bool
	OpenedAt       time.Time
}

// FreezeAccount freezes an active ledger account.
type FreezeAccount struct {
	AccountID string
	Reason    string
	FrozenAt  time.Time
}

// CloseAccount closes a zero-balance account.
type CloseAccount struct {
	AccountID     string
	PostedBalance int64
	ClosedAt      time.Time
}

// AccountRef summarizes the authoritative state of an account leg loaded
// inside the posting transaction.
type AccountRef struct {
	AccountID string
	Currency  string
	Status    AccountStatus
	Exists    bool
}

// PostJournalEntry posts a balanced double-entry pair for a settled transfer.
// Internal policy-only command (not exposed in public/commands/).
type PostJournalEntry struct {
	JournalEntryID  string
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	ProviderRef     string
	PostedAt        time.Time
	DebitAccount    AccountRef
	CreditAccount   AccountRef
}

// PostReversalJournalEntry posts a balanced reversing double-entry pair for a
// reversed transfer using a distinct deterministic reversal stream identity.
// Internal policy-only command (not exposed in public/commands/).
type PostReversalJournalEntry struct {
	JournalEntryID  string
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	ProviderRef     string
	ReversedBy      string
	Reason          string
	PostedAt        time.Time
	DebitAccount    AccountRef
	CreditAccount   AccountRef
}

// DecideOpenAccount validates and opens a new Account.
func DecideOpenAccount(state Account, cmd OpenAccount) ([]any, error) {
	if state.Exists {
		return nil, ErrDuplicateAccount
	}
	if strings.TrimSpace(cmd.AccountID) == "" ||
		strings.TrimSpace(cmd.OwnerName) == "" ||
		strings.TrimSpace(cmd.AccountNumber) == "" ||
		strings.TrimSpace(cmd.RoutingNumber) == "" ||
		!ValidAccountType(cmd.AccountType) ||
		!money.IsValidCurrency(cmd.Currency) ||
		cmd.OpenedAt.IsZero() {
		return nil, ErrInvalidAccountRequest
	}
	return []any{eventsv1.AccountOpened{
		AccountID:      strings.TrimSpace(cmd.AccountID),
		OwnerName:      strings.TrimSpace(cmd.OwnerName),
		AccountNumber:  strings.TrimSpace(cmd.AccountNumber),
		RoutingNumber:  strings.TrimSpace(cmd.RoutingNumber),
		AccountType:    cmd.AccountType,
		Currency:       cmd.Currency,
		AllowOverdraft: cmd.AllowOverdraft,
		OpenedAt:       cmd.OpenedAt.UTC(),
	}}, nil
}

// DecideFreezeAccount transitions an active account to frozen.
func DecideFreezeAccount(state Account, cmd FreezeAccount) ([]any, error) {
	if !state.Exists {
		return nil, ErrAccountNotFound
	}
	if state.Status != AccountStatusActive {
		return nil, ErrAccountNotActive
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.FrozenAt.IsZero() {
		return nil, ErrInvalidAccountRequest
	}
	return []any{eventsv1.AccountFrozen{
		AccountID: state.ID,
		Reason:    reason,
		FrozenAt:  cmd.FrozenAt.UTC(),
	}}, nil
}

// DecideCloseAccount closes an account whose posted balance is zero.
func DecideCloseAccount(state Account, cmd CloseAccount) ([]any, error) {
	if !state.Exists {
		return nil, ErrAccountNotFound
	}
	if state.Status == AccountStatusClosed {
		return nil, ErrAccountNotActive
	}
	if cmd.PostedBalance != 0 {
		return nil, ErrAccountNonZeroBalance
	}
	if cmd.ClosedAt.IsZero() {
		return nil, ErrInvalidAccountRequest
	}
	return []any{eventsv1.AccountClosed{
		AccountID: state.ID,
		ClosedAt:  cmd.ClosedAt.UTC(),
	}}, nil
}

// DecidePostJournalEntry validates and emits a balanced JournalEntryPosted event.
// Duplicate deliveries for an already-posted TransferID return nil, nil (no-op).
// Overdraft checks are intentionally NOT enforced in Release 1 so confirmed
// provider settlement callbacks can always be booked.
func DecidePostJournalEntry(state JournalEntry, cmd PostJournalEntry) ([]any, error) {
	if state.Posted {
		return nil, nil // idempotent no-op by transfer_id stream identity
	}
	if strings.TrimSpace(cmd.JournalEntryID) == "" ||
		strings.TrimSpace(cmd.TransferID) == "" ||
		strings.TrimSpace(cmd.DebitAccountID) == "" ||
		strings.TrimSpace(cmd.CreditAccountID) == "" ||
		cmd.DebitAccountID == cmd.CreditAccountID ||
		cmd.AmountMinor <= 0 ||
		!money.IsValidCurrency(cmd.Currency) {
		return nil, ErrUnbalancedJournalEntry
	}
	if !cmd.DebitAccount.Exists || cmd.DebitAccount.Status == AccountStatusClosed {
		return nil, ErrAccountNotFoundOrInactive
	}
	if !cmd.CreditAccount.Exists || cmd.CreditAccount.Status == AccountStatusClosed {
		return nil, ErrAccountNotFoundOrInactive
	}
	if cmd.DebitAccount.Currency != cmd.Currency || cmd.CreditAccount.Currency != cmd.Currency {
		return nil, ErrCurrencyMismatch
	}
	if strings.TrimSpace(cmd.ProviderRef) == "" || cmd.PostedAt.IsZero() {
		return nil, ErrUnbalancedJournalEntry
	}
	return []any{eventsv1.JournalEntryPosted{
		JournalEntryID:  strings.TrimSpace(cmd.JournalEntryID),
		TransferID:      strings.TrimSpace(cmd.TransferID),
		DebitAccountID:  strings.TrimSpace(cmd.DebitAccountID),
		CreditAccountID: strings.TrimSpace(cmd.CreditAccountID),
		AmountMinor:     cmd.AmountMinor,
		Currency:        cmd.Currency,
		ProviderRef:     strings.TrimSpace(cmd.ProviderRef),
		PostedAt:        cmd.PostedAt.UTC(),
	}}, nil
}

// DecidePostReversalJournalEntry validates and emits a balanced
// ReversalJournalEntryPosted event. Duplicate deliveries on the deterministic
// reversal stream return nil, nil (no-op). Overdraft checks are intentionally
// NOT enforced so confirmed reversals can always be booked.
func DecidePostReversalJournalEntry(state JournalEntry, cmd PostReversalJournalEntry) ([]any, error) {
	if state.Posted {
		return nil, nil // idempotent no-op by deterministic reversal stream identity
	}
	if strings.TrimSpace(cmd.JournalEntryID) == "" ||
		strings.TrimSpace(cmd.TransferID) == "" ||
		strings.TrimSpace(cmd.DebitAccountID) == "" ||
		strings.TrimSpace(cmd.CreditAccountID) == "" ||
		cmd.DebitAccountID == cmd.CreditAccountID ||
		cmd.AmountMinor <= 0 ||
		!money.IsValidCurrency(cmd.Currency) {
		return nil, ErrUnbalancedJournalEntry
	}
	if !cmd.DebitAccount.Exists || cmd.DebitAccount.Status == AccountStatusClosed {
		return nil, ErrAccountNotFoundOrInactive
	}
	if !cmd.CreditAccount.Exists || cmd.CreditAccount.Status == AccountStatusClosed {
		return nil, ErrAccountNotFoundOrInactive
	}
	if cmd.DebitAccount.Currency != cmd.Currency || cmd.CreditAccount.Currency != cmd.Currency {
		return nil, ErrCurrencyMismatch
	}
	if strings.TrimSpace(cmd.ProviderRef) == "" ||
		strings.TrimSpace(cmd.ReversedBy) == "" ||
		strings.TrimSpace(cmd.Reason) == "" ||
		cmd.PostedAt.IsZero() {
		return nil, ErrUnbalancedJournalEntry
	}
	return []any{eventsv1.ReversalJournalEntryPosted{
		JournalEntryID:  strings.TrimSpace(cmd.JournalEntryID),
		TransferID:      strings.TrimSpace(cmd.TransferID),
		DebitAccountID:  strings.TrimSpace(cmd.DebitAccountID),
		CreditAccountID: strings.TrimSpace(cmd.CreditAccountID),
		AmountMinor:     cmd.AmountMinor,
		Currency:        cmd.Currency,
		ProviderRef:     strings.TrimSpace(cmd.ProviderRef),
		ReversedBy:      strings.TrimSpace(cmd.ReversedBy),
		Reason:          strings.TrimSpace(cmd.Reason),
		PostedAt:        cmd.PostedAt.UTC(),
	}}, nil
}
