package v1

import "time"

// ErasePatronContact is the public v1 command contract for erasing patron contact info.
type ErasePatronContact struct {
	PatronID string
	ErasedAt time.Time
}
