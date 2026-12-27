package domain

import "errors"

var (
	// ErrPatronNotEligible indicates the patron is unknown, suspended, or erased.
	ErrPatronNotEligible = errors.New("patron not eligible")
	// ErrCopyNotAvailable indicates the copy is unknown, checked out, quarantined, or retired.
	ErrCopyNotAvailable = errors.New("copy not available")
	// ErrPatronLoanLimitExceeded indicates the patron already holds 5 active loans.
	ErrPatronLoanLimitExceeded = errors.New("patron loan limit exceeded")
	// ErrCopyAlreadyCheckedOut indicates the copy already has an active loan.
	ErrCopyAlreadyCheckedOut = errors.New("copy already checked out")
	// ErrLoanNotFound indicates the loan does not exist.
	ErrLoanNotFound = errors.New("loan not found")
	// ErrLoanAlreadyReturned indicates the loan was already returned.
	ErrLoanAlreadyReturned = errors.New("loan already returned")
	// ErrInvalidLoanDetails indicates malformed loan inputs or invalid timestamps.
	ErrInvalidLoanDetails = errors.New("invalid loan details")
)
