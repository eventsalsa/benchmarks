package queries

import "time"

type PatronView struct {
	PatronID           string
	FullName           string
	Email              string
	Phone              string
	Status             string
	SuspensionReason   string
	SuspendedAt        *time.Time
	SuspensionLiftedAt *time.Time
	RegisteredAt       time.Time
	UpdatedAt          time.Time
	ErasedAt           *time.Time
}

type CopyView struct {
	CopyID           string
	ISBN             string
	Title            string
	Author           string
	Status           string
	ActiveLoanID     string
	QuarantineReason string
	RegisteredAt     time.Time
	UpdatedAt        time.Time
}

type LoanView struct {
	LoanID      string
	CopyID      string
	PatronID    string
	Status      string
	BorrowedAt  time.Time
	DueAt       time.Time
	ReturnedAt  *time.Time
	Condition   string
	OverdueDays int64
}

type LateFeeView struct {
	LateFeeID   string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AmountCents int64
	Status      string
	AssessedAt  time.Time
	PaidAt      *time.Time
}

type AuditEntryView struct {
	AuditID     string
	LoanID      string
	CopyID      string
	PatronID    string
	Condition   string
	OverdueDays int64
	RecordedAt  time.Time
}

type GetPatronV1 struct{ PatronID string }
type GetPatronByEmailV1 struct{ Email string }
type GetCopyV1 struct{ CopyID string }
type GetLoanV1 struct{ LoanID string }
type ListLoansByCopyV1 struct{ CopyID string }
type ListLateFeesByLoanV1 struct{ LoanID string }
type ListAuditEntriesByLoanV1 struct{ LoanID string }
