package public

import "errors"

var (
	// ErrInvalidExpense indicates invalid expense submission attributes.
	ErrInvalidExpense = errors.New("invalid expense")
	// ErrExpenseAlreadyExists indicates a conflicting expense id already exists.
	ErrExpenseAlreadyExists = errors.New("expense already exists")
	// ErrExpenseNotFound indicates the expense does not exist.
	ErrExpenseNotFound = errors.New("expense not found")
	// ErrInvalidReceipt indicates invalid or conflicting receipt attributes.
	ErrInvalidReceipt = errors.New("invalid receipt")
	// ErrExpenseAlreadyDecided indicates the expense is already approved or rejected.
	ErrExpenseAlreadyDecided = errors.New("expense already decided")
	// ErrSelfApprovalForbidden indicates the submitter attempted to decide their own expense.
	ErrSelfApprovalForbidden = errors.New("self-approval forbidden")
	// ErrMissingRejectionReason indicates a rejection without a reason.
	ErrMissingRejectionReason = errors.New("missing rejection reason")
	// ErrInvalidApprover indicates missing approver identity.
	ErrInvalidApprover = errors.New("invalid approver")
	// ErrConflict indicates a transient optimistic concurrency conflict that exhausted retries.
	ErrConflict = errors.New("concurrency conflict")
)
