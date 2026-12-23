package domain

import "errors"

var (
	ErrPatronNotFound          = errors.New("patron not found")
	ErrPatronAlreadyRegistered = errors.New("patron already registered")
	ErrInvalidFullName         = errors.New("full name is invalid")
	ErrInvalidEmail            = errors.New("email is invalid")
	ErrInvalidPhone            = errors.New("phone is invalid")
	ErrPatronContactErased     = errors.New("patron contact is erased")
	ErrPatronSuspended         = errors.New("patron is suspended")

	ErrCopyNotFound      = errors.New("copy not found")
	ErrCopyAlreadyExists = errors.New("copy already exists")
	ErrInvalidCopyTitle  = errors.New("copy title is invalid")
	ErrCopyQuarantined   = errors.New("copy is quarantined")
	ErrCopyNotOnLoan     = errors.New("copy is not on loan")
	ErrCopyNotAvailable  = errors.New("copy is not available")

	ErrLoanNotFound           = errors.New("loan not found")
	ErrLoanAlreadyExists      = errors.New("loan already exists")
	ErrLoanAlreadyReturned    = errors.New("loan already returned")
	ErrInvalidDueDate         = errors.New("due date is invalid")
	ErrInvalidReturnCondition = errors.New("return condition is invalid")
	ErrInvalidReturnTime      = errors.New("return time is invalid")

	ErrInvalidLateFee  = errors.New("late fee is invalid")
	ErrLateFeeConflict = errors.New("late fee conflict")

	ErrReturnAuditConflict = errors.New("return audit conflict")
)
