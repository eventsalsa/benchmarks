package v1

import "time"

// RegisterPatron is the public v1 command contract for registering a patron.
type RegisterPatron struct {
	PatronID     string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
}
