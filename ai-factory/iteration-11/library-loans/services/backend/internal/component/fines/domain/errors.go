package domain

import "errors"

var (
	ErrInvalidFineAmount   = errors.New("fines: invalid fine amount")
	ErrFineAlreadyAssessed = errors.New("fines: fine already assessed for loan")
	ErrFineNotFound        = errors.New("fines: fine not found")
	ErrFineNotUnpaid       = errors.New("fines: fine not unpaid")
	ErrMissingWaiveReason  = errors.New("fines: waive reason required")
)
