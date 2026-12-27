package v1

import "time"

// PatronRegistered is emitted when a new patron is registered.
type PatronRegistered struct {
	PatronID     string    `json:"patron_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        *string   `json:"phone,omitempty"`
	Address      *string   `json:"address,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
}

// PatronContactUpdated is emitted when a patron's contact details are updated.
type PatronContactUpdated struct {
	PatronID  string    `json:"patron_id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	Phone     *string   `json:"phone,omitempty"`
	Address   *string   `json:"address,omitempty"`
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

// SuspensionOverridden is emitted when a manager overrides a patron's suspension.
type SuspensionOverridden struct {
	PatronID     string    `json:"patron_id"`
	Reason       string    `json:"reason"`
	OverriddenBy string    `json:"overridden_by"`
	OverriddenAt time.Time `json:"overridden_at"`
}

// PatronDataErased is emitted when a patron's personal data is erased.
type PatronDataErased struct {
	PatronID string    `json:"patron_id"`
	ErasedAt time.Time `json:"erased_at"`
}
