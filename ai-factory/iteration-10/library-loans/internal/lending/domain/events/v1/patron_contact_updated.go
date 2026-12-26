package v1

import "time"

type PatronContactUpdated struct {
	PatronID  string    `json:"patron_id"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	UpdatedAt time.Time `json:"updated_at"`
}
