package v1

import "time"

type ListReturnAudits struct {
	LoanID string
}

type ReturnAuditView struct {
	LoanID       string
	CopyID       string
	PatronID     string
	ReturnedAt   time.Time
	Condition    string
	OverdueDays  int64
	LateFeeCents int64
}

type ReturnAuditListView struct {
	Items []ReturnAuditView
}
