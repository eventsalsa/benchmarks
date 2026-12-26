package v1

import "time"

type PatronErased struct {
	PatronID string    `json:"patron_id"`
	ErasedAt time.Time `json:"erased_at"`
}
