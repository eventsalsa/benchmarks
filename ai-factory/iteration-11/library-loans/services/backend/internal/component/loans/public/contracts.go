package public

import "time"

const (
	TopicCopyCheckedOut      = "loans.integration.copy_checked_out.v1"
	TopicCopyReturnedIntact  = "loans.integration.copy_returned_intact.v1"
	TopicCopyReturnedDamaged = "loans.integration.copy_returned_damaged.v1"
	TopicLoanLateFeeIncurred = "loans.integration.loan_late_fee_incurred.v1"
)

type CheckoutCopy struct {
	LoanID   string
	PatronID string
	CopyID   string
}

type ReturnCopy struct {
	LoanID     string
	Condition  string
	ReturnedAt *time.Time
}

type SyncPatronStatus struct {
	PatronID string
	Status   string
	SyncedAt time.Time
}

type SyncCopyStatus struct {
	CopyID   string
	Status   string
	SyncedAt time.Time
}

type ListPatronLoans struct {
	PatronID string
}

type GetLoan struct {
	LoanID string
}

type LoanView struct {
	LoanID          string     `json:"loan_id"`
	PatronID        string     `json:"patron_id"`
	CopyID          string     `json:"copy_id"`
	Status          string     `json:"status"`
	CheckedOutAt    time.Time  `json:"checked_out_at"`
	DueAt           time.Time  `json:"due_at"`
	ReturnedAt      *time.Time `json:"returned_at,omitempty"`
	ReturnCondition string     `json:"return_condition,omitempty"`
	DaysOverdue     int64      `json:"days_overdue"`
	LateFeeCents    int64      `json:"late_fee_cents"`
}

type CopyCheckedOutContract struct {
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CopyID       string    `json:"copy_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

type CopyReturnedContract struct {
	LoanID     string    `json:"loan_id"`
	PatronID   string    `json:"patron_id"`
	CopyID     string    `json:"copy_id"`
	Condition  string    `json:"condition"`
	ReturnedAt time.Time `json:"returned_at"`
}

type LoanLateFeeIncurredContract struct {
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	DaysOverdue int64     `json:"days_overdue"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	AssessedAt  time.Time `json:"assessed_at"`
}
