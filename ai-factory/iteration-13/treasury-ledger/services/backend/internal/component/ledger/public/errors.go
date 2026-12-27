package public

import "errors"

var (
	ErrInvalidAccountRequest     = errors.New("invalid account request")
	ErrDuplicateAccount          = errors.New("duplicate account")
	ErrAccountNotFound           = errors.New("account not found")
	ErrAccountNotActive          = errors.New("account not active")
	ErrAccountNonZeroBalance     = errors.New("account has non-zero balance")
	ErrUnbalancedJournalEntry    = errors.New("unbalanced journal entry")
	ErrCurrencyMismatch          = errors.New("currency mismatch")
	ErrAccountNotFoundOrInactive = errors.New("account not found or inactive")
)
