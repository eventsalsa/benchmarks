package public

import "errors"

var (
	ErrInvalidCopyDetails    = errors.New("invalid copy details")
	ErrCopyAlreadyRegistered = errors.New("copy already registered")
	ErrCopyNotFound          = errors.New("copy not found")
	ErrInvalidCheckout       = errors.New("invalid checkout")
	ErrCopyAlreadyCheckedOut = errors.New("copy already checked out")
	ErrInvalidLoanDuration   = errors.New("invalid loan duration")
	ErrInvalidLoanID         = errors.New("invalid loan id")
	ErrInvalidReturn         = errors.New("invalid return")
	ErrLoanNotActive         = errors.New("loan not active for copy")
	ErrLateFeeNotFound       = errors.New("late fee not found")
	ErrConcurrencyConflict   = errors.New("concurrency conflict")
)
