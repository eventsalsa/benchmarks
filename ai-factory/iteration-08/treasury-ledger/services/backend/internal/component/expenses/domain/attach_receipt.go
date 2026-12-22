package domain

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
)

// AttachReceipt attaches supporting receipt metadata to a submitted expense.
type AttachReceipt struct {
	ExpenseID  string
	ReceiptID  string
	StorageURI string
	AttachedAt string
}

// DecideAttachReceipt validates the command and emits ReceiptAttached.
func DecideAttachReceipt(state Expense, cmd AttachReceipt) ([]any, error) {
	if strings.TrimSpace(cmd.ReceiptID) == "" || strings.TrimSpace(cmd.StorageURI) == "" {
		return nil, ErrInvalidReceipt
	}
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if state.isFinalized() {
		return nil, ErrExpenseFinalized
	}
	if !state.isSubmitted() {
		return nil, ErrExpenseFinalized
	}
	if state.hasReceipt(cmd.ReceiptID) {
		return nil, nil
	}

	return []any{eventsv1.ReceiptAttached{
		ExpenseID:  cmd.ExpenseID,
		ReceiptID:  cmd.ReceiptID,
		StorageURI: cmd.StorageURI,
		AttachedAt: cmd.AttachedAt,
	}}, nil
}
