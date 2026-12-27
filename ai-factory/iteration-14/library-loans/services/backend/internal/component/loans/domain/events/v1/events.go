package v1

import "time"

// CopyCheckedOut is emitted when a copy is checked out to a patron.
type CopyCheckedOut struct {
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CopyID       string    `json:"copy_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

// CopyReturned is emitted when a checked-out copy is returned.
type CopyReturned struct {
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	DueAt       time.Time `json:"due_at"`
	ReturnedAt  time.Time `json:"returned_at"`
	OverdueDays int64     `json:"overdue_days"`
	Damaged     bool      `json:"damaged"`
}

// PatronEligibilitySynced is emitted when patron eligibility is synchronized into loans.
type PatronEligibilitySynced struct {
	PatronID  string    `json:"patron_id"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CopyAvailabilitySynced is emitted when copy availability is synchronized into loans.
type CopyAvailabilitySynced struct {
	CopyID    string    `json:"copy_id"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}
