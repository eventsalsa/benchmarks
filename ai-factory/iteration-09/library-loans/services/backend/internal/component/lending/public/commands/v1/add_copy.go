package v1

import "time"

// AddCopy is the public v1 command contract for adding a physical copy.
type AddCopy struct {
	CopyID  string
	Title   string
	ISBN    *string
	AddedAt time.Time
}
