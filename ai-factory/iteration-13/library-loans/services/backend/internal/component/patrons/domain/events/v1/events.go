// Package events holds immutable v1 domain events for the patrons bounded context.
package events

import "time"

// PatronRegistered is emitted when a new patron is registered.
type PatronRegistered struct {
	PatronID         string    `json:"patron_id"`
	MembershipNumber string    `json:"membership_number"`
	FullName         string    `json:"full_name"`
	Email            string    `json:"email"`
	Phone            string    `json:"phone"`
	Address          string    `json:"address"`
	RegisteredAt     time.Time `json:"registered_at"`
}

// PatronContactUpdated is emitted when a patron's contact details are updated.
type PatronContactUpdated struct {
	PatronID  string    `json:"patron_id"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PatronSuspended is emitted when an active patron is suspended.
type PatronSuspended struct {
	PatronID    string    `json:"patron_id"`
	Reason      string    `json:"reason"`
	SuspendedAt time.Time `json:"suspended_at"`
}

// PatronReinstated is emitted when a suspended patron is reinstated.
type PatronReinstated struct {
	PatronID     string    `json:"patron_id"`
	ReinstatedAt time.Time `json:"reinstated_at"`
}

// PatronErased is emitted when a patron is irreversibly erased.
type PatronErased struct {
	PatronID string    `json:"patron_id"`
	ErasedAt time.Time `json:"erased_at"`
}
