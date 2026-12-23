package v1

import "time"

// PatronRegistered records a newly registered patron.
type PatronRegistered struct {
	PatronID     string    `json:"patron_id"`
	FullName     string    `json:"full_name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	RegisteredAt time.Time `json:"registered_at"`
}

func (PatronRegistered) isEvent() {}
