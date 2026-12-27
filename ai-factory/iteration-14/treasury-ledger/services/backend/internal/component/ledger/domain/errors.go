package domain

import "errors"

// Exported business refusal sentinel errors for the ledger bounded context.
var (
	ErrInvalidAccountRequest   = errors.New("invalid account request")
	ErrDuplicateAccountCode    = errors.New("duplicate account code")
	ErrAccountNotFound         = errors.New("account not found")
	ErrAccountAlreadyClosed    = errors.New("account already closed")
	ErrAccountBalanceNonZero   = errors.New("account balance non-zero")
	ErrInvalidJournalEntry     = errors.New("invalid journal entry")
	ErrUnbalancedJournalEntry  = errors.New("unbalanced journal entry")
	ErrCurrencyMismatch        = errors.New("currency mismatch")
	ErrAccountNotFoundOrClosed = errors.New("account not found or closed")
	ErrJournalEntryConflict    = errors.New("journal entry conflict")
)
