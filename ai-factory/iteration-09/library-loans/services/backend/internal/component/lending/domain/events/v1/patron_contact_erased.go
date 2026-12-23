package v1

import "time"

// PatronContactErased records permanent erasure of a patron's contact details.
type PatronContactErased struct {
	PatronID string    `json:"patron_id"`
	ErasedAt time.Time `json:"erased_at"`
}

func (PatronContactErased) isEvent() {}
