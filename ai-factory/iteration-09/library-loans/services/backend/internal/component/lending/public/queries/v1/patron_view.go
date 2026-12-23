package v1

import "time"

type PatronView struct {
	PatronID      string
	FullName      string
	Email         string
	Phone         string
	ContactErased bool
	Suspended     bool
	SuspendedAt   *time.Time
	RegisteredAt  time.Time
	UpdatedAt     time.Time
}
