package v1

import "time"

// CopyRegistered is emitted when a new physical book copy is registered.
type CopyRegistered struct {
	CopyID       string    `json:"copy_id"`
	ISBN         string    `json:"isbn"`
	Title        string    `json:"title"`
	Author       string    `json:"author"`
	Branch       string    `json:"branch"`
	RegisteredAt time.Time `json:"registered_at"`
}

// CopyCheckedOut is emitted when a copy is marked checked out.
type CopyCheckedOut struct {
	CopyID     string    `json:"copy_id"`
	LoanID     string    `json:"loan_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// CopyRestocked is emitted when an intact copy is returned and restocked.
type CopyRestocked struct {
	CopyID     string    `json:"copy_id"`
	LoanID     string    `json:"loan_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// CopyQuarantined is emitted when a copy is quarantined due to damage.
type CopyQuarantined struct {
	CopyID     string    `json:"copy_id"`
	LoanID     *string   `json:"loan_id,omitempty"`
	Reason     string    `json:"reason"`
	OccurredAt time.Time `json:"occurred_at"`
}

// CopyReleasedFromQuarantine is emitted when a quarantined copy becomes available again.
type CopyReleasedFromQuarantine struct {
	CopyID     string    `json:"copy_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// CopyRetired is emitted when a copy is permanently retired.
type CopyRetired struct {
	CopyID     string    `json:"copy_id"`
	Reason     string    `json:"reason"`
	OccurredAt time.Time `json:"occurred_at"`
}
