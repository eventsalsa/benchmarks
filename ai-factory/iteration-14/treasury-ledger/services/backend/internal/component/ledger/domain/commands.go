package domain

import "time"

// Valid account classifications matching specs/ledger/domain.md.
const (
	AccountTypeAsset     = "asset"
	AccountTypeLiability = "liability"
	AccountTypeEquity    = "equity"
	AccountTypeRevenue   = "revenue"
	AccountTypeExpense   = "expense"
)

// Valid account statuses.
const (
	AccountStatusOpen   = "open"
	AccountStatusClosed = "closed"
)

// Valid posting leg directions.
const (
	DirectionDebit  = "debit"
	DirectionCredit = "credit"
)

// Valid journal entry types matching specs/ledger/domain.md.
const (
	EntryTypeManual     = "manual"
	EntryTypeSettlement = "settlement"
	EntryTypeReversal   = "reversal"
)

// IsValidEntryType reports whether t is a supported journal entry classification.
func IsValidEntryType(t string) bool {
	switch t {
	case EntryTypeManual, EntryTypeSettlement, EntryTypeReversal:
		return true
	default:
		return false
	}
}

// IsValidAccountType reports whether t is a supported ledger account type.
func IsValidAccountType(t string) bool {
	switch t {
	case AccountTypeAsset, AccountTypeLiability, AccountTypeEquity, AccountTypeRevenue, AccountTypeExpense:
		return true
	default:
		return false
	}
}

// ComputeBalanceMinor calculates signed account balance per standard accounting polarity.
// asset/expense: debit - credit; liability/equity/revenue: credit - debit.
func ComputeBalanceMinor(accountType string, debitTotal, creditTotal int64) int64 {
	switch accountType {
	case AccountTypeAsset, AccountTypeExpense:
		return debitTotal - creditTotal
	default:
		return creditTotal - debitTotal
	}
}

// OpenAccount opens a new ledger account with initial zero balance.
type OpenAccount struct {
	AccountID   string
	Code        string
	Name        string
	AccountType string
	Currency    string
	OpenedBy    string
	OpenedAt    time.Time
}

// CloseAccount closes an existing open zero-balance account.
type CloseAccount struct {
	AccountID string
	ClosedBy  string
	Reason    string
	ClosedAt  time.Time
}

// JournalLineInput defines one leg of a PostJournalEntry command.
type JournalLineInput struct {
	AccountID   string
	Direction   string
	AmountMinor int64
	Currency    string
}

// PostJournalEntry posts an immutable balanced double-entry journal entry.
type PostJournalEntry struct {
	EntryID          string
	SourceTransferID string
	EntryType        string
	ReversesEntryID  string
	IdempotencyKey   string
	Currency         string
	Description      string
	PostedBy         string
	PostedAt         time.Time
	Lines            []JournalLineInput
}
