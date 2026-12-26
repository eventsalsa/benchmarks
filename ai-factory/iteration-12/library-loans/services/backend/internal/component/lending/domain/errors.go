package domain

import "errors"

var (
	ErrInvalidLoanPeriod   = errors.New("invalid loan period")
	ErrCopyAlreadyChecked  = errors.New("copy already checked out")
	ErrLoanNotFound        = errors.New("loan not found")
	ErrLoanAlreadyReturned = errors.New("loan already returned")
)
