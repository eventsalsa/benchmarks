package commands

import "time"

// ReturnCopy is the public command contract for returning a checked-out copy.
type ReturnCopy struct {
	CopyID     string
	PatronID   string
	ReturnRef  string
	ReturnedAt time.Time
}
