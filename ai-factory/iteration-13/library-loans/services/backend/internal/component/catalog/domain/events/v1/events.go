// Package events holds immutable v1 domain events for the catalog bounded context.
package events

import "time"

// BookAdded is emitted when a new book title is added.
type BookAdded struct {
	BookID        string    `json:"book_id"`
	ISBN          string    `json:"isbn"`
	Title         string    `json:"title"`
	Author        string    `json:"author"`
	PublishedYear int64     `json:"published_year"`
	AddedAt       time.Time `json:"added_at"`
}

// BookUpdated is emitted when book metadata is updated.
type BookUpdated struct {
	BookID        string    `json:"book_id"`
	Title         string    `json:"title"`
	Author        string    `json:"author"`
	PublishedYear int64     `json:"published_year"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// CopyAdded is emitted when a physical copy is added for a book.
type CopyAdded struct {
	CopyID  string    `json:"copy_id"`
	BookID  string    `json:"book_id"`
	Barcode string    `json:"barcode"`
	AddedAt time.Time `json:"added_at"`
}

// CopyCheckedOut is emitted when a copy is marked checked out.
type CopyCheckedOut struct {
	CopyID    string    `json:"copy_id"`
	LoanID    string    `json:"loan_id"`
	CheckedAt time.Time `json:"checked_at"`
}

// CopyRestocked is emitted when a copy returns to available stock.
type CopyRestocked struct {
	CopyID      string    `json:"copy_id"`
	LoanID      *string   `json:"loan_id,omitempty"`
	RestockedAt time.Time `json:"restocked_at"`
}

// CopyQuarantined is emitted when a copy is quarantined due to damage.
type CopyQuarantined struct {
	CopyID        string    `json:"copy_id"`
	LoanID        *string   `json:"loan_id,omitempty"`
	Reason        string    `json:"reason"`
	QuarantinedAt time.Time `json:"quarantined_at"`
}

// CopyQuarantineReleased is emitted when a quarantined copy is cleared.
type CopyQuarantineReleased struct {
	CopyID     string    `json:"copy_id"`
	ReleasedAt time.Time `json:"released_at"`
}

// CopyRetired is emitted when a copy is permanently retired.
type CopyRetired struct {
	CopyID    string    `json:"copy_id"`
	Reason    string    `json:"reason"`
	RetiredAt time.Time `json:"retired_at"`
}
