package domain

import (
	"strings"

	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

// ExpenseApprovedNotice is the local anti-corruption representation of the
// expenses.integration.expense_approved.v2 contract.
type ExpenseApprovedNotice struct {
	ExpenseID   string
	SubmitterID string
	ApproverID  string
	AmountCents int64
	Currency    string
	CostCenter  string
	ApprovedAt  string
}

// ExpenseApprovedPolicy translates an approved expense contract notice into a QueuePayout command.
type ExpenseApprovedPolicy struct{}

// OnExpenseApproved derives the deterministic QueuePayout command from the notice.
func (ExpenseApprovedPolicy) OnExpenseApproved(notice ExpenseApprovedNotice, queuedAt string) QueuePayout {
	currency := notice.Currency
	if strings.TrimSpace(currency) == "" {
		currency = eventsv2.DefaultCurrency
	}
	costCenter := notice.CostCenter
	if strings.TrimSpace(costCenter) == "" {
		costCenter = eventsv2.DefaultCostCenter
	}
	return QueuePayout{
		PayoutID:    PayoutIDFor(notice.ExpenseID),
		ExpenseID:   notice.ExpenseID,
		RecipientID: notice.SubmitterID,
		AmountCents: notice.AmountCents,
		Currency:    currency,
		CostCenter:  costCenter,
		QueuedAt:    queuedAt,
	}
}
