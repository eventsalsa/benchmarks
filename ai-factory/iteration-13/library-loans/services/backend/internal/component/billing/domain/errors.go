// Package domain implements the pure billing aggregate, fee schedule, and policy.
package domain

import "errors"

// Domain sentinel errors for billing.
var (
	ErrInvalidFineInput    = errors.New("billing: invalid fine input")
	ErrFineNotFound        = errors.New("billing: fine not found")
	ErrFineNotUnpaid       = errors.New("billing: fine is not unpaid")
	ErrInvalidWaiverReason = errors.New("billing: invalid waiver reason")
)
