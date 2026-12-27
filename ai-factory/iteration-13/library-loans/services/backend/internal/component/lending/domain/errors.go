// Package domain implements the pure lending aggregates and decision rules.
package domain

import "errors"

// Domain sentinel errors for lending.
var (
	ErrInvalidLoanInput       = errors.New("lending: invalid loan input")
	ErrPatronNotEligible      = errors.New("lending: patron not eligible to borrow")
	ErrCopyNotAvailable       = errors.New("lending: copy not available for checkout")
	ErrCopyAlreadyCheckedOut  = errors.New("lending: copy already checked out")
	ErrLoanNotFound           = errors.New("lending: loan not found")
	ErrLoanAlreadyReturned    = errors.New("lending: loan already returned")
	ErrInvalidReturnCondition = errors.New("lending: invalid return condition")
)
