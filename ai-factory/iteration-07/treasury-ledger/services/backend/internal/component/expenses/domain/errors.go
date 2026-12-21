package domain

import "errors"

var (
	// ErrInvalidExpense indicates submission attributes are invalid.
	ErrInvalidExpense = errors.New("invalid expense")
	// ErrExpenseAlreadyExists indicates the expense id already exists with differing attributes.
	ErrExpenseAlreadyExists = errors.New("expense already exists")
	// ErrExpenseNotFound indicates no expense exists for the requested id.
	ErrExpenseNotFound = errors.New("expense not found")
	// ErrInvalidReceipt indicates receipt attributes are invalid or conflicting.
	ErrInvalidReceipt = errors.New("invalid receipt")
	// ErrExpenseAlreadyDecided indicates the expense is already approved or rejected.
	ErrExpenseAlreadyDecided = errors.New("expense already decided")
	// ErrSelfApprovalForbidden indicates the submitter attempted to approve or reject their own expense.
	ErrSelfApprovalForbidden = errors.New("self-approval forbidden")
	// ErrMissingRejectionReason indicates a rejection was attempted without a reason.
	ErrMissingRejectionReason = errors.New("missing rejection reason")
	// ErrInvalidApprover indicates an approval or rejection lacked a non-empty approver id.
	ErrInvalidApprover = errors.New("invalid approver")
)
