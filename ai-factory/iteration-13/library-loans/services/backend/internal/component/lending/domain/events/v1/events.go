// Package events holds immutable v1 domain events for the lending bounded context.
package events

import "time"

// LoanCheckedOut is emitted when a copy is checked out to a patron.
type LoanCheckedOut struct {
	LoanID       string    `json:"loan_id"`
	PatronID     string    `json:"patron_id"`
	CopyID       string    `json:"copy_id"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

// LoanReturned is emitted when a loan is returned.
type LoanReturned struct {
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	ReturnedAt  time.Time `json:"returned_at"`
	DueAt       time.Time `json:"due_at"`
	Condition   string    `json:"condition"`
	OverdueDays int64     `json:"overdue_days"`
	Notes       *string   `json:"notes,omitempty"`
}

// PatronStandingRegistered is emitted when a patron standing becomes active.
type PatronStandingRegistered struct {
	PatronID     string    `json:"patron_id"`
	RegisteredAt time.Time `json:"registered_at"`
}

// PatronStandingSuspended is emitted when a patron standing is suspended.
type PatronStandingSuspended struct {
	PatronID    string    `json:"patron_id"`
	SuspendedAt time.Time `json:"suspended_at"`
}

// PatronStandingReinstated is emitted when a patron standing is reinstated.
type PatronStandingReinstated struct {
	PatronID     string    `json:"patron_id"`
	ReinstatedAt time.Time `json:"reinstated_at"`
}

// PatronStandingClosed is emitted when a patron standing is permanently closed (erased).
type PatronStandingClosed struct {
	PatronID string    `json:"patron_id"`
	ClosedAt time.Time `json:"closed_at"`
}

// CopyRegisteredAvailable is emitted when a new copy enters lending as available.
type CopyRegisteredAvailable struct {
	CopyID    string    `json:"copy_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CopyMarkedAvailable is emitted when a copy becomes available again.
type CopyMarkedAvailable struct {
	CopyID    string    `json:"copy_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CopyMarkedUnavailable is emitted when a copy becomes unavailable (quarantined/retired).
type CopyMarkedUnavailable struct {
	CopyID    string    `json:"copy_id"`
	Reason    string    `json:"reason"`
	UpdatedAt time.Time `json:"updated_at"`
}
