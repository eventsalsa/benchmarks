package domain

import "errors"

var (
	ErrPatronNotEligible      = errors.New("loans: patron not eligible")
	ErrCopyNotAvailable       = errors.New("loans: copy not available")
	ErrMaxActiveLoansReached  = errors.New("loans: max active loans reached")
	ErrCopyAlreadyCheckedOut  = errors.New("loans: copy already checked out")
	ErrLoanNotFound           = errors.New("loans: loan not found")
	ErrLoanAlreadyReturned    = errors.New("loans: loan already returned")
	ErrInvalidReturnCondition = errors.New("loans: invalid return condition")
)
