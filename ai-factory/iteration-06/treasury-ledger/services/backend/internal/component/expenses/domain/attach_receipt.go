package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
)

type AttachReceipt struct {
	ExpenseID  string
	EmployeeID string
	ReceiptID  string
	Filename   string
	AttachedAt string
}

func DecideAttachReceipt(state Expense, cmd AttachReceipt) ([]Event, error) {
	if state.Status == "" {
		return nil, ErrExpenseNotFound
	}
	if state.Status != StatusSubmitted {
		return nil, ErrExpenseNotPending
	}
	if state.EmployeeID != cmd.EmployeeID {
		return nil, ErrWrongEmployee
	}
	if strings.TrimSpace(cmd.ReceiptID) == "" {
		return nil, ErrInvalidReceiptID
	}
	if strings.TrimSpace(cmd.Filename) == "" {
		return nil, ErrFilenameRequired
	}
	for _, receipt := range state.Receipts {
		if receipt.ReceiptID == cmd.ReceiptID {
			return nil, nil
		}
	}
	return []Event{eventsv1.ExpenseReceiptAttached{
		ExpenseID:  cmd.ExpenseID,
		ReceiptID:  cmd.ReceiptID,
		Filename:   cmd.Filename,
		AttachedAt: cmd.AttachedAt,
	}}, nil
}
