package v1

import "time"

// UpdatePatronContact is the public v1 command contract for replacing patron contact info.
type UpdatePatronContact struct {
	PatronID  string
	Email     string
	Phone     string
	UpdatedAt time.Time
}
