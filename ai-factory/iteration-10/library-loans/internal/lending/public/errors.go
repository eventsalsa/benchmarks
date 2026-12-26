package public

import "errors"

var (
	ErrInvalidInput           = errors.New("invalid input")
	ErrEmailAlreadyRegistered = errors.New("email already registered")
	ErrPatronKeyDestroyed     = errors.New("patron key destroyed")
	ErrPatronNotFound         = errors.New("patron not found")
	ErrPatronErased           = errors.New("patron erased")
	ErrPatronSuspended        = errors.New("patron suspended")
	ErrPatronNotSuspended     = errors.New("patron not suspended")

	ErrCopyAlreadyExists = errors.New("copy already exists")
	ErrCopyNotFound      = errors.New("copy not found")
	ErrCopyNotAvailable  = errors.New("copy not available")
	ErrCopyNotBorrowed   = errors.New("copy not borrowed")

	ErrLoanNotFound           = errors.New("loan not found")
	ErrLoanAlreadyReturned    = errors.New("loan already returned")
	ErrInvalidReturnCondition = errors.New("invalid return condition")

	ErrLateFeeNotFound = errors.New("late fee not found")
)
