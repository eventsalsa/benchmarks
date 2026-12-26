package commands

import "time"

type RegisterCopyV1 struct {
	CopyID       string
	ISBN         string
	Title        string
	Author       string
	RegisteredAt time.Time
}

type OpenLoanV1 struct {
	LoanID     string
	CopyID     string
	PatronID   string
	BorrowedAt time.Time
	DueAt      *time.Time
}

type ReturnLoanV1 struct {
	LoanID     string
	Condition  string
	ReturnedAt time.Time
}

type PayLateFeeV1 struct {
	LateFeeID string
	PaidAt    time.Time
}
