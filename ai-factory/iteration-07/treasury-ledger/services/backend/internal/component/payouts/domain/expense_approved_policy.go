package domain

import "strings"

// ExpenseApprovedNotice is the anti-corruption translation of the Expense Approved v2 contract.
type ExpenseApprovedNotice struct {
	ExpenseID   string
	SubmitterID string
	ApproverID  string
	AmountCents int64
	Currency    string
	CostCenter  string
}

// ExpenseApprovedPolicy deterministically translates an approved expense notice into QueuePayout.
func ExpenseApprovedPolicy(notice ExpenseApprovedNotice) QueuePayout {
	costCenter := strings.TrimSpace(notice.CostCenter)
	if costCenter == "" {
		costCenter = "GENERAL"
	}
	return QueuePayout{
		PayoutID:    "payout-" + notice.ExpenseID,
		ExpenseID:   notice.ExpenseID,
		SubmitterID: notice.SubmitterID,
		AmountCents: notice.AmountCents,
		Currency:    notice.Currency,
		CostCenter:  costCenter,
	}
}
