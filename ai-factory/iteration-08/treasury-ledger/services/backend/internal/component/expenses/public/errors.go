// Package public exposes the expenses bounded context contracts and sentinel errors
// consumable by delivery adapters and other bounded contexts.
package public

import "errors"

var (
	// ErrInvalidExpense indicates invalid expense submission input.
	ErrInvalidExpense = errors.New("expenses: invalid expense")
	// ErrExpenseAlreadyExists indicates a conflicting submission for an existing expense id.
	ErrExpenseAlreadyExists = errors.New("expenses: expense already exists")
	// ErrExpenseNotFound indicates no expense exists for the requested identifier.
	ErrExpenseNotFound = errors.New("expenses: expense not found")
	// ErrExpenseFinalized indicates an operation attempted on an approved or rejected expense.
	ErrExpenseFinalized = errors.New("expenses: expense finalized")
	// ErrInvalidReceipt indicates invalid receipt input.
	ErrInvalidReceipt = errors.New("expenses: invalid receipt")
	// ErrInvalidApprover indicates invalid approver input.
	ErrInvalidApprover = errors.New("expenses: invalid approver")
	// ErrSelfApprovalForbidden indicates the submitter attempted to approve or reject their own expense.
	ErrSelfApprovalForbidden = errors.New("expenses: self-approval forbidden")
	// ErrReceiptRequired indicates a receipt is required for an approval above the threshold.
	ErrReceiptRequired = errors.New("expenses: receipt required")
	// ErrInvalidReason indicates invalid rejection reason input.
	ErrInvalidReason = errors.New("expenses: invalid reason")
)
