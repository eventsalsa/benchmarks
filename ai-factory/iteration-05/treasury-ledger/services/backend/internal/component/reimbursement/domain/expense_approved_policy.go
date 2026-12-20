package domain

import "time"

type ApprovedExpenseNotice struct {
	ExpenseID  string
	EmployeeID string
	ApproverID string
	Currency   string
	TotalCents int64
	CostCenter string
	ApprovedAt time.Time
}

func ExpenseApprovedPolicy(notice ApprovedExpenseNotice) RequestPayout {
	return RequestPayout{
		ReimbursementID: notice.ExpenseID,
		ExpenseID:       notice.ExpenseID,
		EmployeeID:      notice.EmployeeID,
		Currency:        notice.Currency,
		AmountCents:     notice.TotalCents,
		CostCenter:      notice.CostCenter,
		RequestedAt:     notice.ApprovedAt,
	}
}
