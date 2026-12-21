package domain

import (
	"fmt"
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

// AttachReceipt is the domain command to attach a receipt to a submitted expense.
type AttachReceipt struct {
	ExpenseID  string
	ReceiptID  string
	StorageKey string
}

// DecideAttachReceipt validates and decides the events emitted by AttachReceipt.
func DecideAttachReceipt(state Expense, cmd AttachReceipt) ([]Event, error) {
	if state.Status == StatusNone {
		return nil, fmt.Errorf("%w: expense %s", ErrExpenseNotFound, cmd.ExpenseID)
	}
	if strings.TrimSpace(cmd.ReceiptID) == "" || strings.TrimSpace(cmd.StorageKey) == "" {
		return nil, fmt.Errorf("%w: receipt id and storage key are required", ErrInvalidReceipt)
	}
	if state.Status == StatusApproved || state.Status == StatusRejected {
		return nil, fmt.Errorf("%w: expense %s is %s", ErrExpenseAlreadyDecided, cmd.ExpenseID, state.Status)
	}
	if existingKey, exists := state.Receipts[cmd.ReceiptID]; exists {
		if existingKey == cmd.StorageKey {
			return nil, nil
		}
		return nil, fmt.Errorf("%w: receipt %s already attached with different storage key", ErrInvalidReceipt, cmd.ReceiptID)
	}

	return []Event{eventsv1.ReceiptAttached{
		ExpenseID:  cmd.ExpenseID,
		ReceiptID:  cmd.ReceiptID,
		StorageKey: cmd.StorageKey,
	}}, nil
}
