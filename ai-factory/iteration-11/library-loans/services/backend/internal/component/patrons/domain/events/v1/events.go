package v1

import "time"

type PatronRegistered struct {
	PatronID     string    `json:"patron_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone,omitempty"`
	Address      string    `json:"address,omitempty"`
	RegisteredAt time.Time `json:"registered_at"`
}

func (PatronRegistered) EventType() string { return "PatronRegistered" }

type PatronContactUpdated struct {
	PatronID  string    `json:"patron_id"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone,omitempty"`
	Address   string    `json:"address,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (PatronContactUpdated) EventType() string { return "PatronContactUpdated" }

type PatronSuspended struct {
	PatronID    string    `json:"patron_id"`
	Reason      string    `json:"reason"`
	SuspendedAt time.Time `json:"suspended_at"`
}

func (PatronSuspended) EventType() string { return "PatronSuspended" }

type PatronReactivated struct {
	PatronID      string    `json:"patron_id"`
	ReactivatedAt time.Time `json:"reactivated_at"`
}

func (PatronReactivated) EventType() string { return "PatronReactivated" }

type PatronErased struct {
	PatronID string    `json:"patron_id"`
	ErasedAt time.Time `json:"erased_at"`
}

func (PatronErased) EventType() string { return "PatronErased" }
