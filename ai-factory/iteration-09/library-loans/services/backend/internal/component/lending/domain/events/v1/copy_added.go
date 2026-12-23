package v1

import "time"

// CopyAdded records a physical copy entering the catalog.
type CopyAdded struct {
	CopyID  string    `json:"copy_id"`
	Title   string    `json:"title"`
	ISBN    *string   `json:"isbn,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

func (CopyAdded) isEvent() {}
