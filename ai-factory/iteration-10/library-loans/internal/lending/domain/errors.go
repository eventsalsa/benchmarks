package domain

import "errors"

var (
	ErrInvalidPatronInput     = errors.New("invalid patron input")
	ErrEmailAlreadyRegistered = errors.New("email already registered")
	ErrPatronKeyDestroyed     = errors.New("patron key destroyed")
	ErrPatronNotFound         = errors.New("patron not found")
	ErrPatronErased           = errors.New("patron erased")
	ErrPatronSuspended        = errors.New("patron suspended")
	ErrPatronNotSuspended     = errors.New("patron not suspended")

	ErrInvalidCopyInput  = errors.New("invalid copy input")
	ErrCopyAlreadyExists = errors.New("copy already exists")
	ErrCopyNotFound      = errors.New("copy not found")
	ErrCopyNotAvailable  = errors.New("copy not available")
	ErrCopyNotBorrowed   = errors.New("copy not borrowed")

	ErrInvalidLoanInput       = errors.New("invalid loan input")
	ErrLoanNotFound           = errors.New("loan not found")
	ErrLoanAlreadyReturned    = errors.New("loan already returned")
	ErrInvalidReturnCondition = errors.New("invalid return condition")

	ErrInvalidLateFeeInput = errors.New("invalid late fee input")
	ErrLateFeeNotFound     = errors.New("late fee not found")

	ErrInvalidAuditEntryInput = errors.New("invalid audit entry input")
)
