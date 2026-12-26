package v1

import "time"

type CopyCheckedOut struct {
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CopyID       string    `json:"copy_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

func (CopyCheckedOut) EventType() string { return "CopyCheckedOut" }

type CopyReturnedIntact struct {
	LoanID     string    `json:"loan_id"`
	PatronID   string    `json:"patron_id"`
	CopyID     string    `json:"copy_id"`
	ReturnedAt time.Time `json:"returned_at"`
}

func (CopyReturnedIntact) EventType() string { return "CopyReturnedIntact" }

type CopyReturnedDamaged struct {
	LoanID     string    `json:"loan_id"`
	PatronID   string    `json:"patron_id"`
	CopyID     string    `json:"copy_id"`
	ReturnedAt time.Time `json:"returned_at"`
}

func (CopyReturnedDamaged) EventType() string { return "CopyReturnedDamaged" }

type LoanLateFeeIncurred struct {
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	DaysOverdue int64     `json:"days_overdue"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	AssessedAt  time.Time `json:"assessed_at"`
}

func (LoanLateFeeIncurred) EventType() string { return "LoanLateFeeIncurred" }

type PatronStatusSynced struct {
	PatronID string    `json:"patron_id"`
	Status   string    `json:"status"`
	SyncedAt time.Time `json:"synced_at"`
}

func (PatronStatusSynced) EventType() string { return "PatronStatusSynced" }

type CopyStatusSynced struct {
	CopyID   string    `json:"copy_id"`
	Status   string    `json:"status"`
	SyncedAt time.Time `json:"synced_at"`
}

func (CopyStatusSynced) EventType() string { return "CopyStatusSynced" }
