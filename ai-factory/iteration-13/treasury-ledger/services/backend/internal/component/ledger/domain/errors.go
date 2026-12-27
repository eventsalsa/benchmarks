package domain

import "errors"

var (
	// ErrInvalidAccountRequest indicates a missing or invalid OpenAccount field.
	ErrInvalidAccountRequest = errors.New("invalid account request")
	// ErrDuplicateAccount indicates an account already exists with the same blind index.
	ErrDuplicateAccount = errors.New("duplicate account")
	// ErrAccountNotFound indicates the target account stream does not exist.
	ErrAccountNotFound = errors.New("account not found")
	// ErrAccountNotActive indicates FreezeAccount was called on a non-active account.
	ErrAccountNotActive = errors.New("account not active")
	// ErrAccountNonZeroBalance indicates CloseAccount was called when posted balance != 0.
	ErrAccountNonZeroBalance = errors.New("account has non-zero balance")
	// ErrUnbalancedJournalEntry indicates invalid legs or non-positive amount on PostJournalEntry.
	ErrUnbalancedJournalEntry = errors.New("unbalanced journal entry")
	// ErrCurrencyMismatch indicates a posting currency differs from debit or credit account currency.
	ErrCurrencyMismatch = errors.New("currency mismatch")
	// ErrAccountNotFoundOrInactive indicates a missing or closed account on PostJournalEntry.
	ErrAccountNotFoundOrInactive = errors.New("account not found or inactive")
)
