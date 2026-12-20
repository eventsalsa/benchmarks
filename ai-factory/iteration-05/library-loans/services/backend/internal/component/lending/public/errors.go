package public

import "errors"

var (
	ErrInvalidCopyMetadata       = errors.New("invalid copy metadata")
	ErrCopyAlreadyCataloged      = errors.New("copy already cataloged")
	ErrInvalidLoanRequest        = errors.New("invalid loan request")
	ErrCopyNotFound              = errors.New("copy not found")
	ErrCopyNotAvailable          = errors.New("copy not available")
	ErrInvalidReturnCondition    = errors.New("invalid return condition")
	ErrLoanNotActive             = errors.New("loan not active")
	ErrCopyNotPendingDisposition = errors.New("copy not pending disposition")
	ErrInvalidClearance          = errors.New("invalid clearance")
	ErrCopyNotQuarantined        = errors.New("copy not quarantined")
	ErrConcurrencyConflict       = errors.New("concurrency conflict")
)
